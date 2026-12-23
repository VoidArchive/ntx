package lender

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/voidarchive/ntx/internal/database"
	"github.com/voidarchive/ntx/internal/database/sqlc"
)

const header = "symbol,fiscal_year,quarter,npl_percent,car_percent,published_date,source_url\n"

const goodRow = "JFL,2082/83,Q4,61.55,-6.14,2026-09-09,https://www.nrb.org.np/fisd/x/\n"

func TestReadMetricsRejectsBadRows(t *testing.T) {
	cases := map[string]string{
		"fiscal_year":          "NFS,2025-2026,Q4,13.83,26.74,2026-09-09,https://www.nrb.org.np/\n",
		"quarter":              "NFS,2082/83,FY,13.83,26.74,2026-09-09,https://www.nrb.org.np/\n",
		"npl_percent":          "NFS,2082/83,Q4,NaN,26.74,2026-09-09,https://www.nrb.org.np/\n",
		"car_percent":          "NFS,2082/83,Q4,13.83,,2026-09-09,https://www.nrb.org.np/\n",
		"after Q4 2082/83":     "NFS,2082/83,Q4,13.83,26.74,2026-07-01,https://www.nrb.org.np/\n",
		"source_url":           "NFS,2082/83,Q4,13.83,26.74,2026-09-09,\n",
		"JFL 2082/83 Q4 appea": goodRow,
	}
	for want, row := range cases {
		_, err := ReadMetrics(strings.NewReader(header + goodRow + row))
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "row 3") {
			t.Errorf("%s: got err %v", want, err)
		}
	}
	for want, file := range map[string]string{"header must be": "symbol\nJFL\n", "no rows": header} {
		if _, err := ReadMetrics(strings.NewReader(file)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got err %v", want, err)
		}
	}
}

func TestSyncMetricsReplacesTheTable(t *testing.T) {
	ctx := context.Background()
	db := database.OpenTestSQL(t)
	q := sqlc.New(db)
	if err := q.UpsertCompany(ctx, sqlc.UpsertCompanyParams{
		ID: 1, Name: "Janaki Finance", Symbol: "JFL", Status: "A", Sector: "Finance", InstrumentType: "Equity",
	}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "metrics.csv")
	sync := func(body string) error {
		t.Helper()
		if err := os.WriteFile(path, []byte(header+body), 0o600); err != nil {
			t.Fatal(err)
		}
		return SyncMetrics(ctx, db, path)
	}
	stored := func(want float64) {
		t.Helper()
		rows, err := q.ListSectorLenderMetrics(ctx, "Finance")
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].NplPercent != want || rows[0].CarPercent != -6.14 {
			t.Fatalf("got %+v, want one row at NPL %v", rows, want)
		}
	}
	// NOPE has no company: warned about, and the rest still load.
	if err := sync(goodRow + strings.Replace(goodRow, "JFL", "NOPE", 1)); err != nil {
		t.Fatal(err)
	}
	stored(61.55)
	if err := sync(strings.Replace(goodRow, "61.55", "60", 1)); err != nil {
		t.Fatal(err)
	}
	stored(60)
	if err := sync(goodRow + goodRow); err == nil {
		t.Fatal("a repeated row should fail the load")
	}
	stored(60)
	if err := SyncMetrics(ctx, db, filepath.Join(t.TempDir(), "missing.csv")); err != nil {
		t.Fatalf("a missing file should be skipped, got %v", err)
	}
	stored(60)
}

// The committed file must load, so a bad edit fails CI and not the API's start.
func TestRepoMetricsLoad(t *testing.T) {
	f, err := os.Open("../../../../data/lender_metrics.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := ReadMetrics(f); err != nil {
		t.Fatal(err)
	}
}
