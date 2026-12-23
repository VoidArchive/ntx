package portfolio

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"testing"

	"connectrpc.com/connect"

	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
	"github.com/voidarchive/ntx/gen/go/ntx/v1/ntxv1connect"
	"github.com/voidarchive/ntx/internal/database/sqlc"
)

func ptr(v float64) *float64 { return &v }

func bankRow(t *testing.T, c ntxv1connect.PortfolioServiceClient, m *ntxv1.BankMetric) error {
	t.Helper()
	_, err := c.UpsertBankMetric(context.Background(), connect.NewRequest(&ntxv1.UpsertBankMetricRequest{Metric: m}))
	return err
}

func seedFiling(t *testing.T, q *sqlc.Queries, fy, quarter string) {
	t.Helper()
	must(t, q.UpsertFundamental(context.Background(), sqlc.UpsertFundamentalParams{
		CompanyID: 1, FiscalYear: fy, Quarter: quarter,
		Eps:       sql.NullFloat64{Float64: 20, Valid: true},
		SourceUrl: sql.NullString{String: "https://nepalstock.com/men/" + quarter, Valid: true},
	}))
}

// A bank row without its period, filing date or source is refused (ADR 0002).
func TestBankRowsNeedProvenance(t *testing.T) {
	c, q := clientAndDB(t, testToken)
	book(t, c)
	full := func() *ntxv1.BankMetric {
		return &ntxv1.BankMetric{
			Symbol: "MEN", FiscalYear: "2082/83", Quarter: "Q4", NplPercent: ptr(3.1),
			PublishedDate: "2026-08-20", SourceUrl: "https://men.com.np/q4.pdf",
		}
	}
	for name, edit := range map[string]func(*ntxv1.BankMetric){
		"no source":       func(m *ntxv1.BankMetric) { m.SourceUrl = "" },
		"not a url":       func(m *ntxv1.BankMetric) { m.SourceUrl = "q4.pdf" },
		"no published":    func(m *ntxv1.BankMetric) { m.PublishedDate = "" },
		"no fiscal year":  func(m *ntxv1.BankMetric) { m.FiscalYear = "" },
		"annual":          func(m *ntxv1.BankMetric) { m.Quarter = "FY" },
		"no quarter":      func(m *ntxv1.BankMetric) { m.Quarter = "" },
		"no figure":       func(m *ntxv1.BankMetric) { m.NplPercent = nil },
		"unknown company": func(m *ntxv1.BankMetric) { m.Symbol = "NOPE" },
		"a fund":          func(m *ntxv1.BankMetric) { m.Symbol = "NIBLSF" },
	} {
		m := full()
		edit(m)
		err := bankRow(t, c, m)
		if connect.CodeOf(err) != connect.CodeInvalidArgument && connect.CodeOf(err) != connect.CodeNotFound {
			t.Errorf("%s: got %v", name, err)
		}
	}
	must(t, bankRow(t, c, full()))
	must(t, q.InsertLenderMetric(context.Background(), sqlc.InsertLenderMetricParams{
		CompanyID: 1, FiscalYear: "2082/83", Quarter: "Q4", NplPercent: 3.4, CarPercent: 12.5,
		PublishedDate: "2026-09-01", SourceUrl: "https://www.nrb.org.np/q4",
	}))
	res, err := c.GetHoldingStory(
		context.Background(),
		connect.NewRequest(&ntxv1.GetHoldingStoryRequest{Symbol: "MEN"}),
	)
	must(t, err)
	// Each figure keeps its own source: the published NPL is listed beside the typed one.
	var got []string
	for _, f := range res.Msg.GetBankFigures() {
		got = append(got, fmt.Sprintf("%s %s %g %s %s",
			f.GetPeriod(), f.GetMetric(), f.GetValue(), f.GetSourceName(), f.GetPublishedDate()))
	}
	want := []string{
		"Q4 2082/83 npl_percent 3.1 you typed 2026-08-20",
		"Q4 2082/83 npl_percent 3.4 Nepal Rastra Bank 2026-09-01",
		"Q4 2082/83 car_percent 12.5 Nepal Rastra Bank 2026-09-01",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("bank figures %q", got)
	}
}

// The gate holds on the Q4 row; when Q1 fundamentals land without the owner's
// figures it turns to Needs data for that quarter, and holds again once entered.
func TestBankGateFollowsTheQuarters(t *testing.T) {
	c, q := clientAndDB(t, testToken)
	book(t, c)
	seedFiling(t, q, "2025-2026", "Fourth Quarter")
	must(t, bankRow(t, c, &ntxv1.BankMetric{
		Symbol: "MEN", FiscalYear: "2082/83", Quarter: "Q4", NplPercent: ptr(3.1),
		PublishedDate: "2026-08-20", SourceUrl: "https://men.com.np/q4.pdf",
	}))
	gate(t, c, &ntxv1.UpsertGateRequest{
		Symbol: "MEN", Kind: ntxv1.GateKind_GATE_KIND_METRIC, Metric: "npl_percent",
		Direction: ntxv1.GateDirection_GATE_DIRECTION_ABOVE, Threshold: 5,
	})
	gate(t, c, &ntxv1.UpsertGateRequest{
		Symbol: "MEN", Kind: ntxv1.GateKind_GATE_KIND_METRIC, Metric: "npl_percent",
		Direction: ntxv1.GateDirection_GATE_DIRECTION_NOT_BELOW_PRIOR,
	})
	men := func() *ntxv1.Holding {
		res, err := c.GetHoldingStory(
			context.Background(),
			connect.NewRequest(&ntxv1.GetHoldingStoryRequest{Symbol: "MEN"}),
		)
		must(t, err)
		return res.Msg.GetHolding()
	}
	assertGates(t, men().GetGates(), []string{
		"holds Q4 2082/83 NPL above 5%", "needs data Q4 2082/83 NPL not below the prior quarter",
	})

	seedFiling(t, q, "2026-2027", "First Quarter")
	g := men().GetGates()
	assertGates(t, g, []string{
		"needs data Q1 2083/84 NPL above 5%", "needs data Q1 2083/84 NPL not below the prior quarter",
	})
	if g[0].Value != nil || g[1].GetPrior() != 3.1 {
		t.Errorf("missing quarter carries value %v, prior %v", g[0].Value, g[1].Prior)
	}

	must(t, bankRow(t, c, &ntxv1.BankMetric{
		Symbol: "MEN", FiscalYear: "2083/84", Quarter: "Q1", NplPercent: ptr(2.9),
		PublishedDate: "2026-11-05", SourceUrl: "https://men.com.np/q1.pdf",
	}))
	assertGates(t, men().GetGates(), []string{
		"holds Q1 2083/84 NPL above 5%", "holds Q1 2083/84 NPL not below the prior quarter",
	})
}

// published is the row data/lender_metrics.csv gives a lender for one quarter.
func published(id int64, year, quarter string, npl, car float64) sqlc.LenderMetric {
	return sqlc.LenderMetric{
		CompanyID: id, FiscalYear: year, Quarter: quarter, NplPercent: npl, CarPercent: car,
		PublishedDate: "2026-11-27", SourceUrl: "https://www.nrb.org.np/q1",
	}
}

func TestTypedFiguresWinOverPublishedOnesPerFigure(t *testing.T) {
	blankNPL := bankRowFor(3, "2083/84", "Q1", 0, 13, 5e7)
	blankNPL.NplPercent.Valid = false
	got := bankQuarters(
		[]sqlc.ListBankMetricsRow{
			bankRowFor(2, "2083/84", "Q1", 2, 14, 5e7),
			blankNPL,
			bankRowFor(4, "2083/84", "Q1", 2, 14, 5e7),
		},
		[]sqlc.LenderMetric{
			published(
				1,
				"2083/84",
				"Q1",
				3,
				12.5,
			),
			published(2, "2083/84", "Q1", 9, 9),
			published(3, "2083/84", "Q1", 4, 11),
		},
	)
	for name, tt := range map[string]struct {
		id       int64
		npl, car float64
		nplFrom  string
		carFrom  string
	}{
		"published only":         {1, 3, 12.5, fromNRB, fromNRB},
		"both, typed wins":       {2, 2, 14, fromOwner, fromOwner},
		"typed with a blank NPL": {3, 4, 13, fromNRB, fromOwner},
		"typed only":             {4, 2, 14, fromOwner, fromOwner},
	} {
		if len(got[tt.id]) != 1 {
			t.Fatalf("%s: %d quarters", name, len(got[tt.id]))
		}
		npl, car := got[tt.id][0].figures["npl_percent"], got[tt.id][0].figures["car_percent"]
		if npl.GetValue() != tt.npl || npl.GetSourceName() != tt.nplFrom || car.GetValue() != tt.car ||
			car.GetSourceName() != tt.carFrom {
			t.Errorf("%s: NPL %v, CAR %v", name, npl, car)
		}
	}
	if len(got[5]) != 0 {
		t.Errorf("a company neither names has figures: %v", got[5])
	}
}

// The published figures decide a gate for their own quarter, and one from before the
// latest filing is named but never judged. The export carries none of them.
func TestGateReadsPublishedFigures(t *testing.T) {
	c, q := clientAndDB(t, testToken)
	ctx := context.Background()
	_, err := c.UpsertHolding(ctx, connect.NewRequest(&ntxv1.UpsertHoldingRequest{Symbol: "MEN"}))
	must(t, err)
	gate(t, c, &ntxv1.UpsertGateRequest{
		Symbol: "MEN", Kind: ntxv1.GateKind_GATE_KIND_METRIC, Metric: "npl_percent",
		Direction: ntxv1.GateDirection_GATE_DIRECTION_ABOVE, Threshold: 5, Periods: 1,
	})
	read := func() *ntxv1.Gate { return readBook(t, c).GetHoldings()[0].GetGates()[0] }

	if g := read(); g.GetVerdict() != NeedsData || g.LastKnown != nil {
		t.Errorf("a company with no bank figures: %v", g)
	}
	before := export(t, c)
	must(t, q.InsertLenderMetric(ctx, sqlc.InsertLenderMetricParams{
		CompanyID: 1, FiscalYear: "2082/83", Quarter: "Q4", NplPercent: 6.2, CarPercent: 11,
		PublishedDate: "2026-09-10", SourceUrl: "https://www.nrb.org.np/q4",
	}))
	if g := read(); g.GetVerdict() != Triggered || g.GetValue() != 6.2 || g.GetPeriod() != "Q4 2082/83" ||
		g.GetSourceName() != fromNRB || g.GetSource() != "https://www.nrb.org.np/q4" {
		t.Errorf("published only: %v", g)
	}
	if after := export(t, c); !bytes.Equal(before, after) {
		t.Errorf("a published figure reached the export:\n%s", after)
	}

	seedFiling(t, q, "2083-2084", "Q1")
	if g := read(); g.GetVerdict() != NeedsData || g.Value != nil || g.GetPeriod() != "Q1 2083/84" ||
		g.GetLastKnown().GetValue() != 6.2 || g.GetLastKnown().GetPeriod() != "Q4 2082/83" {
		t.Errorf("published older than the filing: %v", g)
	}
}

// Published NPL and CAR leave only distributable profit to type; an older quarter's are
// shown with that quarter while the latest one still needs them.
func TestCandidatesReadPublishedFigures(t *testing.T) {
	held, rows, pes, rules := lenders()
	typed := bankRowFor(7, "2083/84", "Q1", 0, 0, 5e7)
	typed.NplPercent.Valid, typed.CarPercent.Valid = false, false
	got := candidates(rows, pes, held, rules, nil, bankQuarters([]sqlc.ListBankMetricsRow{typed}, []sqlc.LenderMetric{
		published(1, "2082/83", "Q4", 3, 12.5),
		published(3, "2083/84", "Q1", 6.49, 13),
		published(
			6,
			"2083/84",
			"Q1",
			1.08,
			12.37,
		),
		published(7, "2083/84", "Q1", 1.95, 13.03),
		published(8, "2082/83", "Q3", 3.99, 14),
	}), day)
	for symbol, want := range map[string][2]string{
		"MLBL":   {TurnedAway, "NPL 6.49% above the 5% ceiling, Q1 2083/84"},
		"SANIMA": {NeedsData, "needs Q1 2083/84 distributable profit"},
		"ICFC":   {Passes, ""},
		"MFIL":   {NeedsData, "needs Q4 2082/83 NPL, CAR and distributable profit"},
	} {
		if c := find(got, symbol); c.GetVerdict() != want[0] || c.GetReason() != want[1] {
			t.Errorf("%s: %s %q, want %s %q", symbol, c.GetVerdict(), c.GetReason(), want[0], want[1])
		}
	}
	mfil := find(got, "MFIL")
	if mfil.NplPercent != nil || mfil.GetMetricsPeriod() != "Q4 2082/83" || len(mfil.GetFigures()) != 2 ||
		mfil.GetFigures()[0].GetPeriod() != "Q3 2082/83" || mfil.GetFigures()[0].GetSourceName() != fromNRB {
		t.Errorf("MFIL %v", mfil)
	}
}
