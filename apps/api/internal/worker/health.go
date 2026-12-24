package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/voidarchive/ntx/internal/database/sqlc"
)

// stepHealth is one step as GET /health/sync shows it. The endpoint is public:
// it says that a step failed, never why.
type stepHealth struct {
	Name        string     `json:"name"`
	Status      string     `json:"status"` // ok, failed or missed
	LastStart   *time.Time `json:"last_start"`
	LastSuccess *time.Time `json:"last_success"`
}

type syncHealth struct {
	OK    bool         `json:"ok"`
	Steps []stepHealth `json:"steps,omitempty"`
}

// ServeSyncHealth answers 200 when every sync step is ok and 503 otherwise, so a
// monitor needs only the status code.
func (w *Worker) ServeSyncHealth(rw http.ResponseWriter, r *http.Request) {
	health, err := w.syncHealth(r.Context(), time.Now())
	if err != nil {
		slog.Error("sync health failed", "err", err)
	}
	rw.Header().Set("Content-Type", "application/json")
	rw.Header().Set("Cache-Control", "no-store")
	if !health.OK {
		rw.WriteHeader(http.StatusServiceUnavailable)
	}
	if err := json.NewEncoder(rw).Encode(health); err != nil {
		slog.Warn("sync health not sent", "err", err)
	}
}

func (w *Worker) syncHealth(ctx context.Context, now time.Time) (syncHealth, error) {
	rows, err := w.queries.ListSyncSteps(ctx)
	if err != nil {
		return syncHealth{}, fmt.Errorf("list sync steps: %w", err)
	}
	return checkSteps(w.jobs(), rows, now)
}

// checkSteps gives every scheduled step a status, in schedule order. A step
// without a row is missed: the scheduler that adds the rows never started.
func checkSteps(jobs []job, rows []sqlc.SyncStep, now time.Time) (syncHealth, error) {
	byName := make(map[string]sqlc.SyncStep, len(rows))
	for _, r := range rows {
		byName[r.Name] = r
	}
	health := syncHealth{OK: true}
	for _, j := range jobs {
		// Steps run one after another, so each may use the time of all before it.
		var allowance time.Duration
		for _, s := range j.steps(now) {
			allowance += s.timeout
			row, known := byName[s.name]
			status := "missed"
			if known {
				due, err := lastDue(j.spec, row.Since, now.Add(-allowance))
				if err != nil {
					return syncHealth{}, err
				}
				status = stepStatus(row, due)
			}
			health.OK = health.OK && status == "ok"
			health.Steps = append(health.Steps, stepHealth{
				Name: s.name, Status: status, LastStart: inNepal(row.LastStart), LastSuccess: inNepal(row.LastSuccess),
			})
		}
	}
	return health, nil
}

// stepStatus compares a step's last outcomes with due, the latest run that must
// have finished by now (zero when there is none yet).
func stepStatus(row sqlc.SyncStep, due time.Time) string {
	if row.LastErrorAt.Valid && (!row.LastSuccess.Valid || row.LastErrorAt.Time.After(row.LastSuccess.Time)) {
		return "failed"
	}
	// An absent success is the zero time, before any due run.
	if row.LastSuccess.Time.Before(due) {
		return "missed"
	}
	return "ok"
}

// lastDue is the latest time spec fires after since and no later than cutoff, or
// the zero time. The spec itself leaves weekends out, so they are never due.
func lastDue(spec string, since, cutoff time.Time) (time.Time, error) {
	schedule, err := specParser.Parse(spec)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse schedule %q: %w", spec, err)
	}
	// Every job runs at least weekly, so older runs need no look.
	from := cutoff.AddDate(0, 0, -8)
	if since.After(from) {
		from = since
	}
	var due time.Time
	for t := schedule.Next(from.In(nepalTime)); !t.After(cutoff); t = schedule.Next(t) {
		due = t
	}
	return due, nil
}

func inNepal(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	npt := t.Time.In(nepalTime).Truncate(time.Second)
	return &npt
}
