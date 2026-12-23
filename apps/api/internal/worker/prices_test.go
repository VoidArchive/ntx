package worker

import (
	"context"
	"testing"

	"github.com/voidarchive/ntx/internal/database/sqlc"
)

func TestOfficialCloseKeepsLiveColumnsAndCorrectsTheChange(t *testing.T) {
	ctx := context.Background()
	_, q := newTestWorker(t)
	if err := q.UpsertCompany(ctx, sqlc.UpsertCompanyParams{
		ID: 131, Name: "Nabil Bank", Symbol: "NABIL", Status: "A", Sector: "Commercial Banks", InstrumentType: "Equity",
	}); err != nil {
		t.Fatal(err)
	}
	live := sqlc.UpsertPriceParams{
		CompanyID: 131, BusinessDate: "2026-12-23",
		OpenPrice: nullFloat64(498), ClosePrice: nullFloat64(510), LastTradedPrice: nullFloat64(510),
		PreviousClose: nullFloat64(500), ChangeAmount: nullFloat64(10), ChangePercent: nullFloat64(2),
		Volume: nullInt64(1000),
	}
	history := sqlc.UpsertPriceParams{
		CompanyID: 131, BusinessDate: "2026-12-23", ClosePrice: nullFloat64(505), Trades: nullInt64(42),
	}
	for _, p := range []sqlc.UpsertPriceParams{live, history} {
		if err := q.UpsertPrice(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	got, err := q.GetLatestPrice(ctx, 131)
	if err != nil {
		t.Fatal(err)
	}
	if got.ClosePrice.Float64 != 505 || got.Trades.Int64 != 42 {
		t.Errorf("history not stored: %+v", got)
	}
	if got.OpenPrice.Float64 != 498 || got.LastTradedPrice.Float64 != 510 || got.PreviousClose.Float64 != 500 ||
		got.Volume.Int64 != 1000 {
		t.Errorf("live columns lost: %+v", got)
	}
	if got.ChangeAmount.Float64 != 5 || !near(got.ChangePercent.Float64, 1) {
		t.Errorf("change = %v (%v%%), want 5 (1%%)", got.ChangeAmount.Float64, got.ChangePercent.Float64)
	}
}
