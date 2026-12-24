package story

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"

	"connectrpc.com/connect"

	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
	"github.com/voidarchive/ntx/internal/database"
	"github.com/voidarchive/ntx/internal/database/sqlc"
)

func TestGetCompanyStory(t *testing.T) {
	ctx := context.Background()
	q := database.OpenTestDB(t)

	seed(t, q)

	res, err := NewService(q).GetCompanyStory(ctx, connect.NewRequest(&ntxv1.GetCompanyStoryRequest{Symbol: "NABIL"}))
	if err != nil {
		t.Fatal(err)
	}
	m := res.Msg
	if got := m.GetClaims()[0].GetText(); got != "Net profit for Q1 2083/84 was Rs 255.51 crore." {
		t.Errorf("first claim = %q", got)
	}
	if got := m.GetClaims()[4].GetText(); got != "PE is 17.16x at Rs 552.00, against a sector median of 17.16x (1 with a PE)." {
		t.Errorf("pe claim = %q", got)
	}
	pb := m.GetStrips()[1]
	if pb.GetRatio() != "pb" || pb.GetSector().GetCount() != 2 {
		t.Errorf("pb strip counts both banks: %v", pb)
	}
	if m.GetStrips()[3].Sector != nil {
		t.Errorf("yield strip without dividends should have no sector range: %v", m.GetStrips()[3])
	}
	if qt := m.GetQuote(); qt.GetChange() != 1 || qt.GetBusinessDateBs() != "Kartik 17, 2083" {
		t.Errorf("quote = %v", qt)
	}
	if qs := m.GetQuarters(); len(qs) != 17 || qs[16].GetLabel() != "Best Q1 in five years" || m.GetHydroEps() != nil {
		t.Errorf("quarters = %d, latest %v, hydro %v", len(qs), qs[len(qs)-1], m.GetHydroEps())
	}
	if m.GetLastFiling() != "Q1 2083/84" {
		t.Errorf("last filing = %q", m.GetLastFiling())
	}

	if m.GetFiscalYears()[0].GetPayout() != "not recorded" {
		t.Errorf("no notices stored: %v", m.GetFiscalYears()[0])
	}
}

// Each quarter carries the PE the check compares: the price at filing over trailing EPS.
func TestGetCompanyStoryTrailingPE(t *testing.T) {
	q := database.OpenTestDB(t)
	seed(t, q)
	res, err := NewService(q).GetCompanyStory(
		context.Background(),
		connect.NewRequest(&ntxv1.GetCompanyStoryRequest{Symbol: "NABIL"}),
	)
	if err != nil {
		t.Fatal(err)
	}
	// Q1 2083/84 filed at a PE of 16.14 on EPS 33.89, so Rs 546.98, over trailing EPS 32.17.
	qs := res.Msg.GetQuarters()
	if math.Abs(qs[16].GetTrailingPe()-17.004) > 1e-2 || qs[0].TrailingPe != nil {
		t.Errorf("trailing pe = %v, first %v", qs[16].GetTrailingPe(), qs[0].TrailingPe)
	}
}

func TestGetCompanyStoryChecks(t *testing.T) {
	q := database.OpenTestDB(t)
	seed(t, q)
	in, err := NewService(q).load(context.Background(), "NABIL")
	if err != nil {
		t.Fatal(err)
	}
	in.Today = "2026-11-03" // the reason depends on how old the filing is
	res := toProto(Build(in))
	// No notices are stored, so the dividend rule cannot be judged; every check names its axis.
	cs := res.GetChecks()
	if len(cs) != 13 || cs[1].GetName() != "Profit growth" || cs[1].GetVerdict() != Holds || !cs[1].GetCounts() ||
		cs[5].GetName() != "Dividend record" || cs[5].GetVerdict() != NeedsHistory ||
		cs[8].GetAxis() != AxisValue || cs[8].GetCounts() {
		t.Errorf("checks = %v", cs)
	}
	// Neither are the two checks on NRB's figures, which leaves too few for a letter.
	const reason = "3 of 8 checks cannot be judged yet: Dividend record, Non-performing loans and Capital ratio."
	if r := res.GetRating(); r.GetLetter() != "" || r.GetReason() != reason || r.GetCoverage() != "5 of 8 checked" {
		t.Errorf("rating = %v", r)
	}
	if p := res.GetPrice(); p.GetLabel() != "fair" || p.GetText() == "" {
		t.Errorf("price = %v", p)
	}
}

func TestGetCompanyStoryUnknownSymbol(t *testing.T) {
	q := database.OpenTestDB(t)
	seed(t, q)
	_, err := NewService(
		q,
	).GetCompanyStory(context.Background(), connect.NewRequest(&ntxv1.GetCompanyStoryRequest{Symbol: "NOPE"}))
	if ce := new(connect.Error); !errors.As(err, &ce) || ce.Code() != connect.CodeNotFound {
		t.Errorf("unknown symbol: %v", err)
	}
}

func TestGetCompanyStoryPayoutOwnershipFunds(t *testing.T) {
	ctx := context.Background()
	q := database.OpenTestDB(t)
	seed(t, q)
	n := nabilNotices[0]
	if err := q.UpsertCorporateAction(ctx, sqlc.UpsertCorporateActionParams{
		CompanyID: n.CompanyID, FiscalYear: n.FiscalYear, BonusPercentage: n.BonusPercentage,
		RightPercentage: n.RightPercentage, CashDividend: n.CashDividend, NoticeUrl: n.NoticeUrl,
	}); err != nil {
		t.Fatal(err)
	}
	o := observation("2026-11-01", 51, 49)
	if err := q.UpsertOwnershipHistory(ctx, sqlc.UpsertOwnershipHistoryParams{
		CompanyID: o.CompanyID, AsOf: o.AsOf, PromoterPercent: o.PromoterPercent, PublicPercent: o.PublicPercent,
	}); err != nil {
		t.Fatal(err)
	}

	res, err := NewService(q).GetCompanyStory(ctx, connect.NewRequest(&ntxv1.GetCompanyStoryRequest{
		Symbol: "NABIL",
		Funds: &ntxv1.FundHoldings{
			Count:        1,
			TotalValue:   319592955,
			LargestName:  "NIBL Sahabhagita Fund",
			LargestValue: 319592955,
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	m := res.Msg
	var kinds []string
	for _, c := range m.GetClaims() {
		kinds = append(kinds, c.GetKind())
	}
	if !slices.Contains(kinds, "payout") || !slices.Contains(kinds, "ownership") || !slices.Contains(kinds, "funds") {
		t.Errorf("claim kinds = %q", kinds)
	}
	if fy := m.GetFiscalYears()[0]; fy.GetYear() != "2082/83" || fy.GetPayout() != "paid" || fy.GetCash() != 12.5 {
		t.Errorf("newest fiscal year = %v", fy)
	}
	if len(m.GetGrowth()) != 4 || len(m.GetOwnership()) != 1 {
		t.Errorf("growth %v, ownership %v", m.GetGrowth(), m.GetOwnership())
	}
}

// seed stores NABIL, API and a loss-making bank in NABIL's sector.
func seed(t *testing.T, q *sqlc.Queries) {
	t.Helper()
	ctx := context.Background()
	loser := sqlc.Company{ID: 1, Name: "Loss Bank", Symbol: "LOSS", Sector: "Commercial Banks"}
	for _, c := range []sqlc.Company{nabil, loser, api} {
		if err := q.UpsertCompany(ctx, sqlc.UpsertCompanyParams{
			ID: c.ID, Name: c.Name, Symbol: c.Symbol, Status: "A", Sector: c.Sector, InstrumentType: "Equity",
		}); err != nil {
			t.Fatal(err)
		}
	}
	seed := map[int64][]fixtureRow{
		nabil.ID: nabilRows,
		loser.ID: {{"2026-2027", "First Quarter", -2, -100, 150, 1e10, -5e7}},
		api.ID:   apiRows,
	}
	for id, rows := range seed {
		for _, f := range fundamentals(id, rows) {
			if err := q.UpsertFundamental(ctx, sqlc.UpsertFundamentalParams{
				CompanyID: f.CompanyID, FiscalYear: f.FiscalYear, Quarter: f.Quarter, Eps: f.Eps, PeRatio: f.PeRatio,
				BookValue: f.BookValue, PaidUpCapital: f.PaidUpCapital, ProfitAmount: f.ProfitAmount,
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, p := range []sqlc.UpsertPriceParams{
		{CompanyID: nabil.ID, BusinessDate: "2026-11-02", ClosePrice: num(551)},
		{CompanyID: nabil.ID, BusinessDate: "2026-11-03", ClosePrice: num(552)},
		{CompanyID: loser.ID, BusinessDate: "2026-11-03", ClosePrice: num(200)},
		{CompanyID: api.ID, BusinessDate: "2026-11-03", ClosePrice: num(340)},
	} {
		p.Volume = sql.NullInt64{Int64: 10, Valid: true} // without one the day had no trades
		if err := q.UpsertPrice(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGetCompanyStoryPeersAndFooter(t *testing.T) {
	q := database.OpenTestDB(t)
	seed(t, q)
	res, err := NewService(q).GetCompanyStory(
		context.Background(),
		connect.NewRequest(&ntxv1.GetCompanyStoryRequest{Symbol: "NABIL"}),
	)
	if err != nil {
		t.Fatal(err)
	}
	m := res.Msg
	// NABIL: 552 / 33.89 EPS, 552 / 233.90 book value. The loss-maker has no PE, so it sorts last.
	ps := m.GetPeers()
	if len(ps) != 2 || ps[0].GetSymbol() != "NABIL" || ps[1].GetSymbol() != "LOSS" ||
		fmt.Sprintf("%.2f %.2f", ps[0].GetPe(), ps[0].GetPb()) != "17.16 2.36" ||
		ps[1].Pe != nil || fmt.Sprintf("%.2f", ps[1].GetPb()) != "1.33" {
		t.Errorf("peers = %v", ps)
	}
	if m.GetSyncedAt() == "" || m.GetFiledAt() == "" || !m.GetFiledAtSeen() {
		t.Errorf("footer: synced %q, filed %q seen %v", m.GetSyncedAt(), m.GetFiledAt(), m.GetFiledAtSeen())
	}
}

func TestQuoteOlderThanTheMarket(t *testing.T) {
	q := database.OpenTestDB(t)
	seed(t, q)
	quote := func() *ntxv1.Quote {
		res, err := NewService(q).GetCompanyStory(
			context.Background(),
			connect.NewRequest(&ntxv1.GetCompanyStoryRequest{Symbol: "NABIL"}),
		)
		if err != nil {
			t.Fatal(err)
		}
		return res.Msg.GetQuote()
	}
	before := quote()
	if err := q.UpsertMarketDay(
		context.Background(),
		sqlc.UpsertMarketDayParams{BusinessDate: before.GetBusinessDate()},
	); err != nil {
		t.Fatal(err)
	}
	if got := quote(); got.GetOld() || got.ChangePercent == nil {
		t.Errorf("a close of the latest session = %v", got)
	}
	if err := q.UpsertMarketDay(
		context.Background(),
		sqlc.UpsertMarketDayParams{BusinessDate: "2099-01-01"},
	); err != nil {
		t.Fatal(err)
	}
	if got := quote(); !got.GetOld() || got.ChangePercent != nil || got.Change != nil {
		t.Errorf("a close from before the latest session = %v", got)
	}
}

func TestSyncRatings(t *testing.T) {
	ctx := context.Background()
	q := database.OpenTestDB(t)
	seed(t, q)
	if err := q.InsertLenderMetric(ctx, sqlc.InsertLenderMetricParams{
		CompanyID: nabil.ID, FiscalYear: "2083/84", Quarter: "Q1", NplPercent: 4.06, CarPercent: 11.66,
	}); err != nil {
		t.Fatal(err)
	}
	if err := SyncRatings(ctx, q); err != nil {
		t.Fatal(err)
	}
	rows, err := q.ListScreener(ctx, RatingVersion)
	if err != nil {
		t.Fatal(err)
	}
	var row sqlc.ListScreenerRow
	for _, r := range rows {
		if r.Symbol == "NABIL" {
			row = r
		}
	}
	// The letter and counts the company page serves, NPL check included.
	res, err := NewService(q).GetCompanyStory(ctx, connect.NewRequest(&ntxv1.GetCompanyStoryRequest{Symbol: "NABIL"}))
	if err != nil {
		t.Fatal(err)
	}
	page := res.Msg.GetRating()
	if !row.Rating.Valid || row.Rating.String != page.GetLetter() || row.Holds.Int64 != int64(page.GetHolds()) ||
		row.Evaluated.Int64 != int64(page.GetEvaluated()) || row.Total.Int64 != int64(page.GetTotal()) {
		t.Errorf("stored rating = %+v, the page says %v", row, page)
	}
	stored := [...]string{row.RatingReason.String, row.CapReason.String, row.PriceLabel.String, row.PriceText.String}
	price := res.Msg.GetPrice()
	if want := [...]string{page.GetReason(), page.GetCapReason(), price.GetLabel(), price.GetText()}; stored != want {
		t.Errorf("stored sentences = %q, the page says %q", stored, want)
	}
	if c := res.Msg.GetChecks()[6]; c.GetName() != "Non-performing loans" || c.GetVerdict() != Holds {
		t.Errorf("npl check = %v", c)
	}
}

func TestPlantsReachTheRating(t *testing.T) {
	ctx := context.Background()
	q := database.OpenTestDB(t)
	seed(t, q)
	if err := q.UpsertHydroPlant(ctx, sqlc.UpsertHydroPlantParams{
		Symbol: "API", Plant: "Upper Naugad", Status: "under_construction",
	}); err != nil {
		t.Fatal(err)
	}
	in, err := NewService(q).load(ctx, "API")
	if err != nil {
		t.Fatal(err)
	}
	in.Today = "2026-11-03"
	if got := Build(in).Rating.Reason; got != "Every plant recorded for the company is still under construction." {
		t.Errorf("reason = %q", got)
	}
}
