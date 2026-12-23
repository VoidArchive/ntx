package database

import (
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"
)

// The two data-deleting migrations run unattended on production, so they are
// checked on rows of the kind stored there.
func TestIngestMigrationsDeleteOnlyDuplicatesAndEarlyFilings(t *testing.T) {
	const before = 20261111120000
	db, err := OpenDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	if err := goose.DownTo(db, "migrations", before); err != nil {
		t.Fatalf("down: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), `
		INSERT INTO companies (id, name, symbol, status, sector, instrument_type) VALUES (1, 'A', 'A', 'A', 'S', 'Equity');
		INSERT INTO corporate_actions (id, company_id, fiscal_year, cash_dividend, notice_headline) VALUES
			(1, 1, '2021-2022', 10, 'Declared'), (2, 1, '2021-2022', 8, 'Revised'),
			(3, 1, '2021-2022', 10, 'Declared'), (4, 1, '2021-2022', 8, 'Revised'), (5, 1, '2020-2021', NULL, 'Declared');
		INSERT INTO fundamentals (id, company_id, fiscal_year, quarter, published_at) VALUES
			(1, 1, '2026-2027', 'Fourth Quarter', '2026-07-30'), (2, 1, '2025-2026', 'Fourth Quarter', '2026-07-28'),
			(3, 1, '2026-2027', 'First Quarter', '2026-10-21'), (4, 1, '2025-2026', '', '2026-02-06'),
			(5, 1, '2024-2025', '', '2026-01-11'), (6, 1, '2026-2027', 'Second Quarter', NULL);`); err != nil {
		t.Fatal(err)
	}
	if err := AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]string{
		"SELECT group_concat(id) FROM (SELECT id FROM corporate_actions ORDER BY id)": "1,2,5",
		"SELECT group_concat(id) FROM (SELECT id FROM fundamentals ORDER BY id)":      "2,3,5,6",
	} {
		var got string
		if err := db.QueryRowContext(t.Context(), query).Scan(&got); err != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", query, got, err, want)
		}
	}
	if err := goose.DownTo(db, "migrations", before); err != nil {
		t.Errorf("down with rows: %v", err)
	}
}
