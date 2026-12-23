package worker

import (
	"context"
	"testing"

	"github.com/voidarchive/ntx/internal/database/sqlc"
	"github.com/voidarchive/ntx/internal/nepse"
)

func TestStoreDividendsKeepsOneRowPerNotice(t *testing.T) {
	ctx := context.Background()
	w, q := newTestWorker(t)
	if err := q.UpsertCompany(ctx, sqlc.UpsertCompanyParams{
		ID: 2807, Name: "ALBSL", Symbol: "ALBSL", Status: "A", Sector: "Microfinance", InstrumentType: "Equity",
	}); err != nil {
		t.Fatal(err)
	}
	// A row from before notice ids were stored.
	if err := q.UpsertCorporateAction(ctx, sqlc.UpsertCorporateActionParams{
		CompanyID: 2807, FiscalYear: "2021-2022", BonusPercentage: nullFloat64(20),
	}); err != nil {
		t.Fatal(err)
	}

	if err := w.storeDividends(ctx, 2807, nil); err != nil {
		t.Fatal(err)
	}
	if rows, err := q.ListCorporateActionsByCompany(ctx, 2807); err != nil || len(rows) != 1 {
		t.Fatalf("an empty feed left %d rows (err %v), want the stored one", len(rows), err)
	}

	// Two notices of one fiscal year: the declaration and its revision.
	feed := []nepse.Dividend{
		{NoticeID: 25663, FiscalYear: "2021-2022", BonusPercentage: 20},
		{NoticeID: 26059, FiscalYear: "2021-2022", BonusPercentage: 14.2857, SubmittedDate: "2023-04-02"},
	}
	if err := w.storeDividends(ctx, 2807, feed); err != nil {
		t.Fatal(err)
	}
	feed[1].SubmittedDate = "" // the next run could not fetch the corporate actions
	if err := w.storeDividends(ctx, 2807, feed); err != nil {
		t.Fatal(err)
	}
	rows, err := q.ListCorporateActionsByCompany(ctx, 2807)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].NoticeID.Int64 != 26059 || rows[1].NoticeID.Int64 != 25663 {
		t.Fatalf("rows = %+v, want notices 26059 then 25663", rows)
	}
	if rows[0].SubmittedDate.String != "2023-04-02" {
		t.Errorf("submitted date = %q, want the stored one kept", rows[0].SubmittedDate.String)
	}
}
