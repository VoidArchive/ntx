package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/voidarchive/ntx/internal/database/sqlc"
	"github.com/voidarchive/ntx/internal/server"
)

func at(day, clock string) sql.NullTime {
	t, err := time.ParseInLocation("2006-01-02 15:04", day+" "+clock, nepalTime)
	if err != nil {
		panic(err)
	}
	return sql.NullTime{Time: t.UTC(), Valid: true}
}

func TestStepStatusFollowsTheSchedule(t *testing.T) {
	const fri, sat, sun, mon = "2026-12-25", "2026-12-26", "2026-12-27", "2026-12-28"
	old := at("2026-12-01", "09:00").Time
	fridayOK := sqlc.SyncStep{Name: "ratings", Since: old, LastStart: at(fri, "15:40"), LastSuccess: at(fri, "15:41")}
	with := func(change func(*sqlc.SyncStep)) []sqlc.SyncStep {
		row := fridayOK
		change(&row)
		return []sqlc.SyncStep{row}
	}
	same := func(*sqlc.SyncStep) {}

	for _, tt := range []struct {
		name string
		rows []sqlc.SyncStep
		now  sql.NullTime
		want string
	}{
		{"friday's run on saturday", with(same), at(sat, "18:00"), "ok"},
		{"friday's run on sunday", with(same), at(sun, "18:00"), "ok"},
		// Ratings is last in the 15:15 job, whose budgets add up to 1 h 57 min.
		{"friday's run a minute before monday's cutoff", with(same), at(mon, "17:11"), "ok"},
		{"no run by monday's cutoff", with(same), at(mon, "17:12"), "missed"},
		{"error after success", with(func(r *sqlc.SyncStep) { r.LastErrorAt = at(fri, "15:42") }), at(sat, "18:00"), "failed"},
		{"success after error", with(func(r *sqlc.SyncStep) { r.LastErrorAt = at(fri, "15:30") }), at(sat, "18:00"), "ok"},
		{"error and never a success", with(func(r *sqlc.SyncStep) {
			r.LastSuccess, r.LastErrorAt = sql.NullTime{}, at(fri, "15:42")
		}), at(sat, "18:00"), "failed"},
		{
			"first known after the slot",
			[]sqlc.SyncStep{{Name: "ratings", Since: at(mon, "15:16").Time}},
			at(mon, "20:00"),
			"ok",
		},
		{
			"first known long ago and never ran",
			[]sqlc.SyncStep{{Name: "ratings", Since: old}},
			at(mon, "09:00"),
			"missed",
		},
		{"started, never finished, before the cutoff", with(func(r *sqlc.SyncStep) {
			r.LastStart = at(mon, "15:40")
		}), at(mon, "17:00"), "ok"},
		{"started, never finished, after the cutoff", with(func(r *sqlc.SyncStep) {
			r.LastStart = at(mon, "15:40")
		}), at(mon, "18:00"), "missed"},
		{"no row", nil, at(mon, "09:00"), "missed"},
	} {
		got, err := checkSteps((&Worker{}).jobs(), tt.rows, tt.now.Time)
		if err != nil {
			t.Fatal(err)
		}
		if last := got.Steps[len(got.Steps)-1]; last.Name != "ratings" || last.Status != tt.want {
			t.Errorf("%s: %s is %s, want ratings %s", tt.name, last.Name, last.Status, tt.want)
		}
	}
}

func TestRunStepsRecordsEachOutcome(t *testing.T) {
	ctx := context.Background()
	w, q := newTestWorker(t)
	w.addSyncSteps(ctx)
	before := time.Now()
	fails := true
	steps := []step{
		{"prices", time.Minute, func(context.Context) error {
			if fails {
				return errors.New("feed down")
			}
			return nil
		}},
		{"companies", time.Millisecond, func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}},
		{"ratings", time.Minute, func(context.Context) error { return nil }},
	}
	recorded := func() map[string]sqlc.SyncStep {
		t.Helper()
		rows, err := q.ListSyncSteps(ctx)
		if err != nil {
			t.Fatal(err)
		}
		byName := map[string]sqlc.SyncStep{}
		for _, r := range rows {
			byName[r.Name] = r
		}
		return byName
	}

	w.runSteps(ctx, steps)
	got := recorded()
	for name, wantErr := range map[string]string{
		"prices": "feed down", "companies": context.DeadlineExceeded.Error(), "ratings": "",
	} {
		r := got[name]
		if r.LastError.String != wantErr || r.LastErrorAt.Valid != (wantErr != "") ||
			r.LastSuccess.Valid != (wantErr == "") {
			t.Errorf("%s recorded as %+v, want error %q", name, r, wantErr)
		}
		// The times come back from SQLite as the instants written, not as text or shifted by a zone.
		if r.LastStart.Time.Before(before) || r.LastStart.Time.After(time.Now()) {
			t.Errorf("%s started at %v, want after %v", name, r.LastStart.Time, before)
		}
	}

	fails = false
	w.runSteps(ctx, steps[:1])
	r := recorded()["prices"]
	if r.LastError.String != "feed down" || !r.LastSuccess.Time.After(r.LastErrorAt.Time) {
		t.Errorf("a later success must keep the last error, got %+v", r)
	}

	// A restart must not move since, or a missed run would be forgotten.
	w.addSyncSteps(ctx)
	if again := recorded()["prices"]; !again.Since.Equal(r.Since) {
		t.Errorf("since moved from %v to %v", r.Since, again.Since)
	}
}

func TestEachCompanyFailsAboveOneInTen(t *testing.T) {
	ctx := context.Background()
	w, q := newTestWorker(t)
	for id := int64(1); id <= 20; id++ {
		symbol := fmt.Sprintf("C%d", id)
		if err := q.UpsertCompany(ctx, sqlc.UpsertCompanyParams{
			ID: id, Name: symbol, Symbol: symbol, Status: "A", Sector: "Others", InstrumentType: "Equity",
		}); err != nil {
			t.Fatal(err)
		}
	}
	for failing, want := range map[int64]string{2: "", 3: "ownership: 3 of 20 companies failed"} {
		tried := make(chan int64, 20)
		err := w.EachCompany(ctx, 5, "ownership", func(_ context.Context, c Company) error {
			tried <- c.ID
			if c.ID <= failing {
				return errors.New("bad answer")
			}
			return nil
		})
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != want || len(tried) != 20 {
			t.Errorf("%d of 20 failing: %d tried, error %q, want %q", failing, len(tried), got, want)
		}
	}
}

// newTestServer is the whole API over a worker whose steps are all known and none due.
func newTestServer(t *testing.T) (*Worker, func(method, path string) *httptest.ResponseRecorder) {
	t.Helper()
	w, q := newTestWorker(t)
	w.addSyncSteps(t.Context())
	handler := server.NewServer(w.db, q, w.ServeSyncHealth).Handler
	return w, func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, path, nil))
		return rec
	}
}

func TestSyncHealthListsTheStepsWhenAllAreOK(t *testing.T) {
	ctx := context.Background()
	w, call := newTestServer(t)
	w.runSteps(ctx, []step{{"weather", time.Minute, func(context.Context) error { return nil }}})
	res := call(http.MethodGet, "/health/sync")
	var body struct {
		OK    bool
		Steps []struct {
			Name        string
			Status      string
			LastSuccess *string `json:"last_success"`
		}
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if res.Code != http.StatusOK || !body.OK || len(body.Steps) != 9 {
		t.Fatalf("healthy: %d %s", res.Code, res.Body)
	}
	if s := body.Steps[0]; s.Name != "weather" || s.LastSuccess == nil || !strings.HasSuffix(*s.LastSuccess, "+05:45") {
		t.Errorf("first step %+v, want weather with a Nepal time", s)
	}
	if s := body.Steps[1]; s.Name != "ownership" || s.LastSuccess != nil {
		t.Errorf("second step %+v, want ownership without a success", s)
	}
	if h := res.Header(); h.Get("Content-Type") != "application/json" || h.Get("Cache-Control") != "no-store" {
		t.Errorf("headers %v", h)
	}
	if res := call(http.MethodPost, "/health/sync"); res.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST answered %d", res.Code)
	}
}

func TestSyncHealthFailsWithoutSayingWhy(t *testing.T) {
	ctx := context.Background()
	w, call := newTestServer(t)
	w.runSteps(ctx, []step{{"prices", time.Minute, func(context.Context) error { return errors.New("secret detail") }}})
	res := call(http.MethodGet, "/health/sync")
	if res.Code != http.StatusServiceUnavailable ||
		!strings.Contains(res.Body.String(), `"name":"prices","status":"failed"`) {
		t.Errorf("after a failure: %d %s", res.Code, res.Body)
	}
	if strings.Contains(res.Body.String(), "secret") || strings.Contains(res.Body.String(), "error") {
		t.Errorf("error text served: %s", res.Body)
	}

	_ = w.db.Close()
	res = call(http.MethodGet, "/health/sync")
	if got := strings.TrimSpace(res.Body.String()); res.Code != http.StatusServiceUnavailable || got != `{"ok":false}` {
		t.Errorf("database gone: %d %s", res.Code, got)
	}
	if res := call(http.MethodGet, "/health"); res.Code != http.StatusOK {
		t.Errorf("/health answered %d; Railway gates deploys on it", res.Code)
	}
}
