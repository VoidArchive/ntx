package story

import (
	"strings"
	"testing"

	"github.com/voidarchive/ntx/internal/database/sqlc"
	"github.com/voidarchive/ntx/internal/fiscal"
)

// years builds fiscal-year rows ending 2082/83, newest first.
func years(n int, set func(i int, r *FiscalYear)) Story {
	var s Story
	for i := range n {
		r := FiscalYear{Year: fiscal.Year(2082 - i), Payout: "paid"}
		set(i, &r)
		s.FiscalYears = append(s.FiscalYears, r)
	}
	return s
}

func epsYears(eps ...float64) Story {
	return years(len(eps), func(i int, r *FiscalYear) { r.EPS = ptr(eps[i]) })
}

func bookYears(newest, before float64) Story {
	return years(4, func(i int, r *FiscalYear) { r.BookValue = ptr([]float64{newest, 1, 1, before}[i]) })
}

// cashYear pays cash % of par on one crore shares.
func cashYear(cash, profit float64) Story {
	return years(1, func(_ int, r *FiscalYear) { r.Cash, r.Shares, r.Profit = ptr(cash), ptr(1e7), ptr(profit) })
}

// dividendYears pays cash in the newest years marked true.
func dividendYears(paid ...bool) Story {
	return years(len(paid), func(i int, r *FiscalYear) {
		r.Rights = ptr(10) // a rights issue is not a dividend
		if paid[i] {
			r.Cash = ptr(5)
		}
	})
}

func ratios(pe, own, sector, pb, pbSector float64) Story {
	return Story{Strips: []Strip{
		{Ratio: "pe", Value: &pe, Own: Range{Median: own, Count: ownQuarters}, Sector: Range{Median: sector, Count: 9}},
		{Ratio: "pb", Value: &pb, Sector: Range{Median: pbSector, Count: 9}},
	}}
}

// oneQuarter files Q1 2083/84 alone on a book value of Rs 100, so earnings are priced on its annualized EPS.
func oneQuarter(eps float64) Input {
	return Input{Fundamentals: fundamentals(1, []fixtureRow{{"2026-2027", "First Quarter", eps, 10, 100, 1e9, 1e7}})}
}

func q1Profits(cur, before float64) Input {
	return Input{Fundamentals: fundamentals(1, []fixtureRow{
		{"2025-2026", "First Quarter", 1, 10, 100, 1e9, before},
		{"2026-2027", "First Quarter", 1, 10, 100, 1e9, cur},
	})}
}

func npl(v float64, quarter, year string) Input {
	return Input{
		Company:      nabil,
		Fundamentals: fundamentals(nabil.ID, nabilRows),
		LenderMetrics: []sqlc.ListSectorLenderMetricsRow{
			{CompanyID: nabil.ID, FiscalYear: year, Quarter: quarter, NplPercent: v},
		},
	}
}

func promoters(from, to *float64) Story {
	return Story{Ownership: []Observation{{AsOf: "2025-10-01", Promoter: from}, {AsOf: "2026-05-01", Promoter: to}}}
}

func TestFindings(t *testing.T) {
	four := Input{Fundamentals: fundamentals(131, nabilRows), Today: "2026-11-03"}
	lender := func(_ Story, in Input) (string, string) { return nonPerformingLoans(in) }
	for _, tc := range []struct {
		name string
		eval func(Story, Input) (string, string)
		s    Story
		in   Input
		want string // "" when the check holds
	}{
		{"eps holds", epsGrowth, epsYears(5, 4, 3, 2, 1), four, ""},
		{
			"eps, too few rises", epsGrowth, epsYears(5, 4, 3, 3, 3), four,
			"EPS grew in 2 of the last 4 fiscal years (FY 2079/80 to FY 2082/83); the rule needs 3.",
		},
		{
			"eps, latest a loss", epsGrowth, epsYears(-1, -2, -3, -4, -5), four,
			"EPS grew in 4 of the last 4 fiscal years (FY 2079/80 to FY 2082/83), but FY 2082/83 was a loss of Rs 1.00 per share.",
		},
		{
			"eps, both", epsGrowth, epsYears(-0.001, 4, 3, 3, 3), four,
			"EPS grew in 1 of the last 4 fiscal years (FY 2079/80 to FY 2082/83); the rule needs 3, and FY 2082/83 was a loss of Rs 0.001 per share.",
		},
		{
			"eps, latest zero", epsGrowth, epsYears(0, -2, -3, -4, -5), four,
			"EPS grew in 4 of the last 4 fiscal years (FY 2079/80 to FY 2082/83), but EPS for FY 2082/83 was Rs 0.00.",
		},

		{
			"smaller loss holds", quarterlyProfit,
			Story{},
			q1Profits(-1e7, -2e7),
			"Net loss narrowed to Rs 1.00 crore in Q1 2083/84 from Rs 2.00 crore in Q1 2082/83.",
		},
		{
			"profit fell", quarterlyProfit,
			Story{},
			q1Profits(1e7, 2.5e7),
			"Net profit fell to Rs 1.00 crore in Q1 2083/84 from Rs 2.50 crore in Q1 2082/83.",
		},
		{
			"profit fell under the rounding", quarterlyProfit,
			Story{},
			q1Profits(10010000, 10020000),
			"Net profit fell to Rs 1.001 crore in Q1 2083/84 from Rs 1.002 crore in Q1 2082/83.",
		},
		{
			"profit equal", quarterlyProfit,
			Story{},
			q1Profits(1e7, 1e7),
			"Net profit for Q1 2083/84 was Rs 1.00 crore, the same as in Q1 2082/83.",
		},
		{
			"loss equal", quarterlyProfit,
			Story{},
			q1Profits(-1e7, -1e7),
			"Net loss for Q1 2083/84 was Rs 1.00 crore, the same as in Q1 2082/83.",
		},
		{
			"profit to loss", quarterlyProfit,
			Story{},
			q1Profits(-20000, 1e7),
			"Net profit of Rs 1.000 crore in Q1 2082/83 turned to a net loss of Rs 0.002 crore in Q1 2083/84.",
		},
		{
			"loss widened", quarterlyProfit,
			Story{},
			q1Profits(-3e7, -1e7),
			"Net loss widened to Rs 3.00 crore in Q1 2083/84 from Rs 1.00 crore in Q1 2082/83.",
		},

		{
			"pe own", peOwn, ratios(17.16, 15, 1, 1, 1), four,
			"PE is 17.16x, above its own three-year median of 15.00x (four quarters to Q1 2083/84).",
		},
		{
			"pe own, annualized", peOwn, ratios(17.16, 15, 1, 1, 1), oneQuarter(20),
			"PE is 17.16x, above its own three-year median of 15.00x (annualized EPS, Q1 2083/84).",
		},
		{
			"pe own, level", peOwn, ratios(15.001, 15, 1, 1, 1), four,
			"PE is 15.00x, level with its own three-year median of 15.00x (four quarters to Q1 2083/84).",
		},
		{
			"pe sector", peSector, ratios(37.3, 1, 18.52, 1, 1), four,
			"PE is 37.30x, above the sector median of 18.52x (four quarters to Q1 2083/84, profitable companies only).",
		},
		{
			"pe sector, level", peSector, ratios(18.52, 1, 18.52, 1, 1), four,
			"PE is 18.52x, level with the sector median of 18.52x (four quarters to Q1 2083/84, profitable companies only).",
		},
		{
			"pb sector", pbSector, ratios(1, 1, 1, 1.69, 1.56), four,
			"PB is 1.69x, above the sector median of 1.56x (Q1 2083/84).",
		},
		{
			"pb sector, level", pbSector, ratios(1, 1, 1, 1.56, 1.56), four,
			"PB is 1.56x, level with the sector median of 1.56x (Q1 2083/84).",
		},

		{"roe holds on the line", returnOnEquity, Story{}, oneQuarter(15), ""},
		{
			"roe", returnOnEquity,
			Story{},
			four,
			"Return on equity is 13.75% (four quarters to Q1 2083/84), below the 15% line.",
		},
		{
			"roe, annualized", returnOnEquity,
			Story{},
			oneQuarter(5),
			"Return on equity is 5.00% (annualized EPS, Q1 2083/84), below the 15% line.",
		},
		{
			"roe, just under", returnOnEquity,
			Story{},
			oneQuarter(14.999),
			"Return on equity is 14.999% (annualized EPS, Q1 2083/84), below the 15% line.",
		},
		{
			"roe, a loss", returnOnEquity,
			Story{},
			oneQuarter(-5),
			"Return on equity is -5.00% (annualized EPS, Q1 2083/84), below the 15% line.",
		},

		{
			"dividend, one year", dividendRecord, dividendYears(true, false, true), four,
			"No cash or bonus dividend was paid for FY 2081/82.",
		},
		{
			"dividend, three years", dividendRecord, dividendYears(false, false, false), four,
			"No cash or bonus dividend was paid for FY 2080/81, FY 2081/82 and FY 2082/83.",
		},
		{
			"cash", cashPayout, cashYear(10, 2e8), four,
			"The cash dividend was 50.00% of FY 2082/83 profit, above the 30% line.",
		},
		{
			"cash, on the line", cashPayout, cashYear(3, 1e8), four,
			"The cash dividend was 30.00% of FY 2082/83 profit, at the 30% line.",
		},

		{
			"promoter", promoterHolding, promoters(ptr(60), ptr(51)), four,
			"The promoter share changed on 2026-05-01, within the last 12 months: from 60.00% to 51.00%.",
		},
		{
			"promoter, no earlier figure", promoterHolding, promoters(nil, ptr(51)), four,
			"The promoter share changed on 2026-05-01, within the last 12 months: from not recorded to 51.00%.",
		},

		{
			"book value fell", bookValueGrowth, bookYears(200, 231), four,
			"Book value per share fell to Rs 200.00 in FY 2082/83 from Rs 231.00 in FY 2079/80.",
		},
		{
			"book value equal", bookValueGrowth, bookYears(100, 100), four,
			"Book value per share was Rs 100.00 in FY 2082/83, the same as in FY 2079/80.",
		},

		{
			"npl", lender,
			Story{},
			npl(6.65, "Q2", "2082/83"),
			"Non-performing loans were 6.65% of total loans in Q2 2082/83, above the 5% line. A lender at 5% or more is rated C at best.",
		},
		{
			"npl, on the line", lender,
			Story{},
			npl(5, "Q1", "2083/84"),
			"Non-performing loans were 5.00% of total loans in Q1 2083/84, at the 5% line. A lender at 5% or more is rated C at best.",
		},
	} {
		want := Watch
		if tc.want == "" || strings.Contains(tc.want, "narrowed") {
			want = Holds
		}
		if v, got := tc.eval(tc.s, tc.in); v != want || got != tc.want {
			t.Errorf("%s:\n got %s %q\nwant %s %q", tc.name, v, got, want, tc.want)
		}
	}
}
