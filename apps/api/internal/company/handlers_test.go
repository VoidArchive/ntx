package company

import (
	"context"
	"database/sql"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
	"github.com/voidarchive/ntx/internal/database"
	"github.com/voidarchive/ntx/internal/database/sqlc"
	"github.com/voidarchive/ntx/internal/story"
)

func TestGetFundamentalsCarriesProvenance(t *testing.T) {
	ctx := context.Background()
	q := database.OpenTestDB(t)

	if err := q.UpsertCompany(ctx, sqlc.UpsertCompanyParams{
		ID: 131, Name: "Nabil Bank Limited", Symbol: "NABIL", Status: "A",
		Sector: "Commercial Banks", InstrumentType: "Equity",
	}); err != nil {
		t.Fatal(err)
	}

	const url = "https://www.nepalstock.com.np/api/nots/security/fetchFiles?fileLocation=nabil_user%2F2026-11-02%2FQ1.pdf"
	// First sync predates provenance; the second must fill it in place (backfill by re-running the sync).
	rows := []sqlc.UpsertFundamentalParams{
		{CompanyID: 131, FiscalYear: "2026-2027", Quarter: "First Quarter"},
		{
			CompanyID: 131, FiscalYear: "2026-2027", Quarter: "First Quarter",
			PublishedAt:  sql.NullString{String: "2026-11-02", Valid: true},
			SourceUrl:    sql.NullString{String: url, Valid: true},
			FiscalYearNp: sql.NullString{String: "2083-2084", Valid: true},
		},
		{CompanyID: 131, FiscalYear: "2025-2026", Quarter: "Fourth Quarter"},
	}
	for _, r := range rows {
		if err := q.UpsertFundamental(ctx, r); err != nil {
			t.Fatal(err)
		}
	}

	req := connect.NewRequest(&ntxv1.GetFundamentalsRequest{Symbol: "NABIL"})
	res, err := NewCompanyService(q).GetFundamentals(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	history := res.Msg.GetHistory()
	if len(history) != 2 {
		t.Fatalf("history has %d rows, want 2", len(history))
	}

	tests := []struct {
		name                         string
		got                          *ntxv1.Fundamental
		publishedAt, sourceURL, fyNp *string
	}{
		{"recorded", history[0], new("2026-11-02"), new(url), new("2083-2084")},
		{"not recorded", history[1], nil, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertOptional(t, "published_at", tt.got.PublishedAt, tt.publishedAt)
			assertOptional(t, "source_url", tt.got.SourceUrl, tt.sourceURL)
			assertOptional(t, "fiscal_year_np", tt.got.FiscalYearNp, tt.fyNp)
		})
	}
}

func assertOptional(t *testing.T, field string, got, want *string) {
	t.Helper()
	if (got == nil) != (want == nil) || (got != nil && *got != *want) {
		t.Errorf("%s = %v, want %v", field, deref(got), deref(want))
	}
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func TestFundamentalPeriod(t *testing.T) {
	tests := []struct {
		np, gregorian, quarter, want string
	}{
		{"2083-2084", "2026-2027", "First Quarter", "Q1 2083/84"},
		{"", "2026-2027", "Fourth Quarter", "Q4 2083/84"},
		{"", "2025-2026", "", "FY 2082/83"},
		{"", "unknown", "First Quarter", ""},
	}
	for _, tc := range tests {
		f := sqlc.Fundamental{
			FiscalYear:   tc.gregorian,
			Quarter:      tc.quarter,
			FiscalYearNp: sql.NullString{String: tc.np, Valid: tc.np != ""},
		}
		if got := fundamentalToProto(f).GetPeriod(); got != tc.want {
			t.Fatalf("period(%q, %q, %q) = %q, want %q", tc.np, tc.gregorian, tc.quarter, got, tc.want)
		}
	}
}

func TestListScreener(t *testing.T) {
	ctx := context.Background()
	q := database.OpenTestDB(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []sqlc.UpsertCompanyParams{
		{ID: 131, Name: "Nabil Bank Limited", Symbol: "NABIL", Status: "A", Sector: "Commercial Banks", InstrumentType: "Equity"},
		{ID: 200, Name: "Unfiled Co", Symbol: "UNF", Status: "A", Sector: "Hotels And Tourism", InstrumentType: "Equity"},
		{ID: 300, Name: "Four Quarters Bank", Symbol: "FQB", Status: "A", Sector: "Commercial Banks", InstrumentType: "Equity"},
	} {
		must(q.UpsertCompany(ctx, c))
	}
	must(q.UpsertPrice(ctx, sqlc.UpsertPriceParams{
		CompanyID: 131, BusinessDate: "2026-11-03",
		ClosePrice: sql.NullFloat64{Float64: 552, Valid: true},
		Turnover:   sql.NullFloat64{Float64: 1e8, Valid: true},
	}))
	must(q.UpsertFundamental(ctx, sqlc.UpsertFundamentalParams{
		CompanyID: 131, FiscalYear: "2026-2027", Quarter: "First Quarter",
		Eps:       sql.NullFloat64{Float64: 34.5, Valid: true},
		BookValue: sql.NullFloat64{Float64: 240, Valid: true},
	}))
	// Five consecutive quarters, year-to-date as filed: quarter-only profits 20, 30, 40, 30 and 40 million
	// on 10 million shares, so the last four give a trailing EPS of 14 against an annualized 16.
	for _, f := range []struct {
		fy, quarter string
		ytd         float64
	}{
		{"2025-2026", "First Quarter", 20e6},
		{"2025-2026", "Second Quarter", 50e6},
		{"2025-2026", "Third Quarter", 90e6},
		{"2025-2026", "Fourth Quarter", 120e6},
		{"2026-2027", "First Quarter", 40e6},
	} {
		must(q.UpsertFundamental(ctx, sqlc.UpsertFundamentalParams{
			CompanyID: 300, FiscalYear: f.fy, Quarter: f.quarter,
			Eps:           sql.NullFloat64{Float64: 16, Valid: true},
			BookValue:     sql.NullFloat64{Float64: 100, Valid: true},
			PaidUpCapital: sql.NullFloat64{Float64: 1e9, Valid: true},
			ProfitAmount:  sql.NullFloat64{Float64: f.ytd, Valid: true},
		}))
	}
	// A 20% fall is past the daily limit, so the row shows no change.
	must(q.UpsertPrice(ctx, sqlc.UpsertPriceParams{
		CompanyID: 300, BusinessDate: "2026-11-02", ClosePrice: sql.NullFloat64{Float64: 350, Valid: true},
	}))
	must(q.UpsertPrice(ctx, sqlc.UpsertPriceParams{
		CompanyID: 300, BusinessDate: "2026-11-03", ClosePrice: sql.NullFloat64{Float64: 280, Valid: true},
	}))
	must(q.UpsertOwnership(ctx, sqlc.UpsertOwnershipParams{
		CompanyID: 131, ListedShares: sql.NullInt64{Int64: 270_000_000, Valid: true},
	}))
	must(
		q.UpsertCompanyRating(
			ctx,
			sqlc.UpsertCompanyRatingParams{
				CompanyID: 131,
				Letter:    "B",
				Holds:     5,
				Evaluated: 7,
				Total:     8,
				Version:   story.RatingVersion,
				CapReason: "Held at C: the company made a net loss of Rs 1.00 crore in FY 2082/83.",
				Reason:    "No quarterly filing is recorded.", PriceLabel: "low", PriceText: "The sentence.",
			},
		),
	)

	// The newest NRB quarter wins; it need not be the filing's.
	for _, m := range []sqlc.InsertLenderMetricParams{
		{CompanyID: 131, FiscalYear: "2083/84", Quarter: "Q1", NplPercent: 4.06, CarPercent: 11.66},
		{CompanyID: 131, FiscalYear: "2082/83", Quarter: "Q4", NplPercent: 3, CarPercent: 12},
	} {
		must(q.InsertLenderMetric(ctx, m))
	}

	// Bonus alone is 0% cash; NABIL's notice has no figure, so it has no yield.
	must(q.UpsertCorporateAction(ctx, sqlc.UpsertCorporateActionParams{
		CompanyID: 300, FiscalYear: "2025-2026", BonusPercentage: sql.NullFloat64{Float64: 10, Valid: true},
	}))
	must(q.UpsertCorporateAction(ctx, sqlc.UpsertCorporateActionParams{CompanyID: 131, FiscalYear: "2025-2026"}))
	yields, err := q.ListSectorYield(ctx, "Commercial Banks")
	must(err)
	if len(yields) != 1 || yields[0] != 0 {
		t.Errorf("sector yields = %v, want the bonus-only company's 0", yields)
	}

	res, err := NewCompanyService(q).ListScreener(ctx, connect.NewRequest(&ntxv1.ListScreenerRequest{}))
	must(err)

	// A filed company carries every ratio but yield (no figures in its notice); an unfiled one only its identity;
	// one with four consecutive quarters is priced on trailing EPS and says so in its period.
	want := []*ntxv1.ScreenerRow{
		{
			Symbol: "FQB", Name: "Four Quarters Bank", Sector: ntxv1.Sector_SECTOR_COMMERCIAL_BANK,
			Close: proto.Float64(280), Pe: proto.Float64(20), Pb: proto.Float64(2.8), Eps: proto.Float64(14),
			Roe: proto.Float64(14), Yield: proto.Float64(0),
			Period: "4Q to Q1 2083/84", CloseDate: "2026-11-03",
		},
		{
			Symbol: "NABIL", Name: "Nabil Bank Limited", Sector: ntxv1.Sector_SECTOR_COMMERCIAL_BANK, Rating: "B",
			Close: proto.Float64(552), Pe: proto.Float64(16), Pb: proto.Float64(2.3), Eps: proto.Float64(34.5),
			Roe:       proto.Float64(34.5 * 100 / 240),
			MarketCap: proto.Float64(552 * 270_000_000), Turnover: proto.Float64(1e8),
			Period: "Q1 2083/84", CloseDate: "2026-11-03", RatingCoverage: "7 of 8 checked",
			RatingEvaluated: 7, RatingTotal: 8, RatingReason: "No quarterly filing is recorded.",
			RatingCapReason: "Held at C: the company made a net loss of Rs 1.00 crore in FY 2082/83.",
			PriceLabel:      "low", PriceText: "The sentence.",
			NplPercent: proto.Float64(4.06), CarPercent: proto.Float64(11.66), LenderMetricsPeriod: "Q1 2083/84",
		},
		{Symbol: "UNF", Name: "Unfiled Co", Sector: ntxv1.Sector_SECTOR_HOTEL},
	}
	rows := res.Msg.GetRows()
	if len(rows) != len(want) {
		t.Fatalf("rows = %d, want %d", len(rows), len(want))
	}
	for i := range want {
		if !proto.Equal(rows[i], want[i]) {
			t.Errorf("row %d = %v, want %v", i, rows[i], want[i])
		}
	}
}

// The company page and the screener must price the same share count (paid-up capital lags a bonus issue).
func TestMarketCapSharesAgree(t *testing.T) {
	ctx := context.Background()
	q := database.OpenTestDB(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(q.UpsertCompany(ctx, sqlc.UpsertCompanyParams{
		ID: 166, Name: "Deprosc", Symbol: "DDBL", Status: "A", Sector: "Microfinance", InstrumentType: "Equity",
	}))
	must(q.UpsertFundamental(ctx, sqlc.UpsertFundamentalParams{
		CompanyID: 166, FiscalYear: "2026-2027", Quarter: "First Quarter",
		PaidUpCapital: sql.NullFloat64{Float64: 2_055_114_300, Valid: true},
	}))
	must(q.UpsertOwnership(ctx, sqlc.UpsertOwnershipParams{
		CompanyID: 166, ListedShares: sql.NullInt64{Int64: 22_606_257, Valid: true},
	}))
	must(q.UpsertPrice(ctx, sqlc.UpsertPriceParams{
		CompanyID: 166, BusinessDate: "2026-12-23", ClosePrice: sql.NullFloat64{Float64: 761, Valid: true},
	}))
	svc := NewCompanyService(q)
	page, err := svc.GetCompany(ctx, connect.NewRequest(&ntxv1.GetCompanyRequest{Symbol: "DDBL"}))
	must(err)
	list, err := svc.ListScreener(ctx, connect.NewRequest(&ntxv1.ListScreenerRequest{}))
	must(err)
	shares := page.Msg.GetCompany().GetListedShares()
	if got := list.Msg.GetRows()[0].GetMarketCap(); shares != 22_606_257 || got != 761*float64(shares) {
		t.Errorf("page shares %d, screener market cap %.0f", shares, got)
	}
}

// A company that did not trade lately keeps its close and date but has no change today.
func TestScreenerOldCloseHasNoChange(t *testing.T) {
	ctx := context.Background()
	q := database.OpenTestDB(t)
	closes := map[string][]string{
		"AAA": {"2026-12-22", "2026-12-23"},
		"BBB": {"2026-12-22", "2026-12-23"},
		"NLO": {"2026-09-29", "2026-09-30"},
	}
	id := int64(0)
	for symbol, days := range closes {
		id++
		if err := q.UpsertCompany(ctx, sqlc.UpsertCompanyParams{
			ID: id, Name: symbol, Symbol: symbol, Status: "A", Sector: "Others", InstrumentType: "Equity",
		}); err != nil {
			t.Fatal(err)
		}
		for i, day := range days {
			if err := q.UpsertPrice(ctx, sqlc.UpsertPriceParams{
				CompanyID: id, BusinessDate: day, ClosePrice: sql.NullFloat64{Float64: float64(100 + i), Valid: true},
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	res, err := NewCompanyService(q).ListScreener(ctx, connect.NewRequest(&ntxv1.ListScreenerRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res.Msg.GetRows() {
		if old := r.GetSymbol() == "NLO"; (r.ChangePercent == nil) != old || r.Close == nil {
			t.Errorf("%s: close %v, change %v", r.GetSymbol(), r.Close, r.ChangePercent)
		}
	}
}
