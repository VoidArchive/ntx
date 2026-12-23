package worker

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/voidarchive/ntx/internal/database/sqlc"
	"github.com/voidarchive/ntx/internal/nepse"
)

func TestStoreCompaniesRenamesByIDAndDelistsMissing(t *testing.T) {
	ctx := context.Background()
	w, q := newTestWorker(t)

	day1 := []nepse.Company{
		{
			ID:             131,
			Name:           "Nabil Bank",
			Symbol:         "NABIL",
			Status:         "A",
			Sector:         "Commercial Banks",
			InstrumentType: "Equity",
		},
		{
			ID:             502,
			Name:           "Kumari Bank",
			Symbol:         "KBL",
			Status:         "A",
			Sector:         "Commercial Banks",
			InstrumentType: "Equity",
		},
	}
	if err := w.storeCompanies(ctx, day1); err != nil {
		t.Fatal(err)
	}

	// After a merger the exchange keeps the id and changes the ticker; KBL stops arriving.
	day2 := []nepse.Company{
		{
			ID:             131,
			Name:           "Nabil Bank",
			Symbol:         "NABL",
			Status:         "A",
			Sector:         "Commercial Banks",
			InstrumentType: "Equity",
		},
	}
	if err := w.storeCompanies(ctx, day2); err != nil {
		t.Fatalf("rename with the same id: %v", err)
	}

	renamed, err := q.GetCompany(ctx, "NABL")
	if err != nil {
		t.Fatalf("new symbol not found: %v", err)
	}
	if renamed.ID != 131 {
		t.Fatalf("new symbol row id = %d, want 131", renamed.ID)
	}
	if _, err := q.GetCompany(ctx, "NABIL"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("old symbol still resolves (err %v)", err)
	}

	gone, err := q.GetCompany(ctx, "KBL")
	if err != nil {
		t.Fatalf("delisted company must keep its row: %v", err)
	}
	if gone.Status != "D" {
		t.Fatalf("missing company status = %q, want D", gone.Status)
	}

	listed, err := q.ListCompanies(ctx, sqlc.ListCompaniesParams{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].Symbol != "NABL" {
		t.Fatalf("listed = %+v, want only NABL", listed)
	}

	if err := w.storeCompanies(ctx, nil); err == nil {
		t.Fatal("an empty feed must not delist every company")
	}
}

func TestStoreCompaniesFreesAReusedTicker(t *testing.T) {
	ctx := context.Background()
	w, q := newTestWorker(t)
	company := func(id int64, symbol string) nepse.Company {
		return nepse.Company{
			ID: id, Name: symbol, Symbol: symbol, Status: "A", Sector: "Hydro Power", InstrumentType: "Equity",
		}
	}
	if err := w.storeCompanies(ctx, []nepse.Company{
		company(1, "AAA"), company(2, "BBB"), company(3, "OLD"), company(4, "GONE"),
	}); err != nil {
		t.Fatal(err)
	}

	// 1 and 2 swap tickers, 5 takes the ticker 3 left behind, and 6 and 7 are bad rows.
	if err := w.storeCompanies(ctx, []nepse.Company{
		company(1, "BBB"), company(2, "AAA"), company(5, "OLD"), company(6, ""), company(7, "OLD"),
	}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct {
		symbol string
		id     int64
		status string
	}{
		{"BBB", 1, "A"},
		{"AAA", 2, "A"},
		{"OLD", 5, "A"},
		{"OLD-3", 3, "D"},
		{"GONE", 4, "D"}, // nobody claimed it, so its page keeps its address
		{"gone", 4, "D"}, // lookups ignore case
	} {
		got, err := q.GetCompany(ctx, want.symbol)
		if err != nil || got.ID != want.id || got.Status != want.status {
			t.Errorf("GetCompany(%q) = %d %q, %v; want %d %q",
				want.symbol, got.ID, got.Status, err, want.id, want.status)
		}
	}
}
