package worker

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/voidarchive/ntx/internal/database/sqlc"
)

// Nepal has no daylight saving, so a fixed zone avoids depending on tzdata.
var nepalTime = time.FixedZone("NPT", 5*3600+45*60)

// specParser reads the job specs for both the scheduler and the health check, so
// the two cannot disagree on when a run is due.
var specParser = cron.NewParser(cron.Second | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

type Scheduler struct {
	c      *cron.Cron
	worker *Worker
}

func NewScheduler(worker *Worker) (*Scheduler, error) {
	c := cron.New(
		cron.WithLocation(nepalTime),
		cron.WithParser(specParser),
	)
	return &Scheduler{c: c, worker: worker}, nil
}

// step is one unit of a scheduled job with its own time budget.
type step struct {
	name    string
	timeout time.Duration
	run     func(context.Context) error
}

// job is one cron entry; steps builds its steps for a run that begins at now (NPT).
type job struct {
	spec  string
	steps func(now time.Time) []step
}

// runSteps runs every step even when an earlier one fails or times out:
// each has its own deadline so a slow step cannot starve the ones after it.
// Outcomes are recorded with ctx, never the step's own: that one may have expired.
func (w *Worker) runSteps(ctx context.Context, steps []step) {
	for _, s := range steps {
		// The health check must never stop the sync it watches.
		record := func(err error) {
			if err != nil {
				slog.Error("sync step not recorded", "step", s.name, "err", err)
			}
		}
		stepCtx, cancel := context.WithTimeout(ctx, s.timeout)
		start := time.Now()
		slog.Info("sync step started", "step", s.name, "timeout", s.timeout)
		record(w.queries.RecordSyncStart(ctx, sqlc.RecordSyncStartParams{LastStart: nowUTC(), Name: s.name}))
		err := s.run(stepCtx)
		cancel()
		if err != nil {
			slog.Error("sync step failed", "step", s.name, "took", time.Since(start), "err", err)
			record(w.queries.RecordSyncError(ctx, sqlc.RecordSyncErrorParams{
				LastErrorAt: nowUTC(), LastError: nullString(err.Error()), Name: s.name,
			}))
			continue
		}
		slog.Info("sync step finished", "step", s.name, "took", time.Since(start))
		record(w.queries.RecordSyncSuccess(ctx, sqlc.RecordSyncSuccessParams{LastSuccess: nowUTC(), Name: s.name}))
	}
}

// nowUTC is a time the SQLite driver reads back: it stores Time.String(), whose
// local zone name does not always parse.
func nowUTC() sql.NullTime { return sql.NullTime{Time: time.Now().UTC(), Valid: true} }

// retry runs run until it succeeds, at most attempts times with a pause between.
// Each attempt has its own deadline, so one hung request does not use up the rest.
func retry(attempts int, timeout, pause time.Duration, run func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error {
		for attempt := 1; ; attempt++ {
			tryCtx, cancel := context.WithTimeout(ctx, timeout)
			err := run(tryCtx)
			cancel()
			if err == nil || attempt == attempts {
				return err
			}
			slog.Warn("sync attempt failed, retrying", "attempt", attempt, "err", err)
			select {
			case <-ctx.Done():
				return err
			case <-time.After(pause):
			}
		}
	}
}

// jobs lists every scheduled job in the order of the day. Start runs it and the
// health check reads it.
func (w *Worker) jobs() []job {
	return []job{
		// Weather every day of the week, holidays included: rivers do not observe them.
		// A plant's first run writes ten years of discharge row by row, so the budget
		// covers a whole fresh table; the daily run takes about a minute.
		{"0 0 6 * * *", func(time.Time) []step {
			return []step{{"weather", 3 * time.Hour, w.SyncWeather}}
		}},
		// NEPSE moved to a Mon-Fri week in April 2026; holidays are caught by SyncPrices via the market status.
		// Ownership and dividends change slowly, so they refresh before the 11:00 open.
		{"0 0 10 * * 1-5", func(time.Time) []step {
			return []step{
				{"ownership", 30 * time.Minute, func(ctx context.Context) error {
					return w.EachCompany(ctx, 1, "ownership", w.SyncOwnership)
				}},
				{"dividends", 30 * time.Minute, func(ctx context.Context) error {
					return w.EachCompany(ctx, 1, "dividends", w.SyncDividends)
				}},
			}
		}},
		// Ten minutes after the 15:05 close, so the feed has settled. Prices go first:
		// they are the one thing that must land every trading day.
		{"0 15 15 * * 1-5", func(now time.Time) []step {
			businessDate := now.Format(time.DateOnly)
			weekAgo := now.AddDate(0, 0, -7).Format(time.DateOnly)
			return []step{
				{"prices", 40 * time.Minute, retry(4, 5*time.Minute, 5*time.Minute, func(ctx context.Context) error {
					return w.SyncPrices(ctx, businessDate)
				})},
				// The live feed's last trade is not the official close, and a day it missed has no
				// row at all: the history carries both. Before the market day, whose breadth reads the
				// closes and whose index figures no later run can fetch again.
				{"price history", 30 * time.Minute, func(ctx context.Context) error {
					return w.EachCompany(ctx, 1, "price history", func(ctx context.Context, c Company) error {
						return w.SyncPriceHistory(ctx, c, weekAgo, businessDate)
					})
				}},
				{"market day", 2 * time.Minute, func(ctx context.Context) error {
					return w.SyncMarketDay(ctx, businessDate)
				}},
				{"companies", 5 * time.Minute, w.SyncCompanies},
				{"fundamentals", 30 * time.Minute, func(ctx context.Context) error {
					return w.EachCompany(ctx, 1, "fundamentals", w.SyncFundamentals)
				}},
				// Last, so the letters read the day's closes and any new filing.
				{"ratings", 10 * time.Minute, w.SyncRatings},
			}
		}},
	}
}

func (s *Scheduler) Start(ctx context.Context) error {
	w := s.worker
	for _, j := range w.jobs() {
		if _, err := s.c.AddFunc(j.spec, func() {
			w.runSteps(ctx, j.steps(time.Now().In(nepalTime)))
		}); err != nil {
			return err
		}
	}
	w.addSyncSteps(ctx)
	s.c.Start()
	return nil
}

// addSyncSteps makes a step known from now, so a fresh deploy does not report
// runs that were scheduled before the step existed.
func (w *Worker) addSyncSteps(ctx context.Context) {
	now := time.Now().UTC()
	for _, j := range w.jobs() {
		for _, s := range j.steps(now) {
			if err := w.queries.AddSyncStep(ctx, sqlc.AddSyncStepParams{Name: s.name, Since: now}); err != nil {
				slog.Error("sync step not added", "step", s.name, "err", err)
			}
		}
	}
}
