package story

import (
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

func epsYears(newest, before float64) Story {
	return years(4, func(i int, r *FiscalYear) { r.EPS = ptr([]float64{newest, 1, 1, before}[i]) })
}

func bookYears(newest, before float64) Story {
	return years(4, func(i int, r *FiscalYear) { r.BookValue = ptr([]float64{newest, 1, 1, before}[i]) })
}

// withBonus records a 10% bonus for every year of the story, newest included.
func withBonus(s Story) Story {
	for i := range s.FiscalYears {
		s.FiscalYears[i].Bonus = ptr(10)
	}
	return s
}

func profitYears(newest, before float64) Story {
	return years(2, func(i int, r *FiscalYear) { r.Profit = ptr([]float64{newest, before}[i]) })
}

func equityYear(eps, book float64) Story {
	return years(1, func(_ int, r *FiscalYear) { r.EPS, r.BookValue = ptr(eps), ptr(book) })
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

// pendingYears are dividendYears whose newest n payouts are not recorded; paid lists the rest.
func pendingYears(n int, paid ...bool) Story {
	s := dividendYears(append(make([]bool, n), paid...)...)
	for i := range n {
		s.FiscalYears[i].Payout = "not recorded"
	}
	return s
}

func ratios(pe, own, sector, pb, pbSector float64) Story {
	return Story{Strips: []Strip{
		{Ratio: "pe", Value: &pe, Own: Range{Median: own, Count: ownQuarters}, Sector: Range{Median: sector, Count: 9}},
		{Ratio: "pb", Value: &pb, Sector: Range{Median: pbSector, Count: 9}},
	}}
}

// oneQuarter files Q1 2083/84 alone on a book value of Rs 100, so earnings are priced on its annualized EPS.
func oneQuarter(eps float64) Input {
	return Input{
		Fundamentals: fundamentals(1, []fixtureRow{{"2026-2027", "First Quarter", eps, 10, 100, 1e9, 1e7}}),
		Today:        "2026-12-24",
	}
}

// nineQuarters files Q1 2081/82 to Q1 2083/84 year-to-date on one crore shares, making
// `before` in each quarter up to Q1 2082/83 and `now` in each of the last four.
func nineQuarters(now, before, book float64) Input {
	var rows []fixtureRow
	names := []string{"First Quarter", "Second Quarter", "Third Quarter", "Fourth Quarter"}
	ytd := 0.0
	for i := range 9 {
		if i%4 == 0 {
			ytd = 0
		}
		if i < 5 {
			ytd += before
		} else {
			ytd += now
		}
		rows = append(
			rows,
			fixtureRow{[]string{"2024-2025", "2025-2026", "2026-2027"}[i/4], names[i%4], 50, 10, book, 1e9, ytd},
		)
	}
	return Input{Fundamentals: fundamentals(1, rows), Today: "2026-12-24"}
}

func paidUp(sector string, rupees float64) Input {
	return Input{
		Company:      sqlc.Company{Sector: sector},
		Fundamentals: fundamentals(1, []fixtureRow{{"2026-2027", "First Quarter", 1, 10, 100, rupees, 1e7}}),
	}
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
	// FY 2084/85 is the last one filed by then, so FY 2082/83 is too old even for growth.
	late := Input{Today: "2028-12-24"}
	for _, tc := range []struct {
		name string
		eval func(Story, Input) (string, string)
		s    Story
		in   Input
		want string // "" when the check holds, NeedsHistory when it cannot be judged
	}{
		{"eps holds", epsGrowth, epsYears(5, 4), four, ""},
		{"eps, too old", epsGrowth, epsYears(5, 4), late, NeedsHistory},
		{"eps, two years only", epsGrowth, years(2, func(_ int, r *FiscalYear) { r.EPS = ptr(1) }), four, NeedsHistory},
		{"eps fell", epsGrowth, epsYears(8, 10), four, "EPS fell to Rs 8.00 in FY 2082/83 from Rs 10.00 in FY 2079/80."},
		// The bonuses for the three years before the newest: 8 x 1.331 = 10.648.
		{"eps, held up by bonuses", epsGrowth, withBonus(epsYears(8, 10)), four, ""},
		{
			"eps fell in spite of bonuses", epsGrowth, withBonus(epsYears(7, 10)), four,
			"EPS fell to Rs 9.32 in FY 2082/83 from Rs 10.00 in FY 2079/80, counting the bonus shares since (Rs 7.00 as filed).",
		},
		{
			"eps, a smaller loss", epsGrowth, epsYears(-1, -5), four,
			"EPS rose to Rs -1.00 in FY 2082/83 from Rs -5.00 in FY 2079/80, and is still not above zero.",
		},
		{"eps equal", epsGrowth, epsYears(4, 4), four, "EPS was Rs 4.00 in FY 2082/83, the same as in FY 2079/80."},

		{"profit, four quarters", profit, Story{}, nineQuarters(1e7, 1e7, 100), ""},
		{
			"a loss over four quarters", profit, profitYears(1e7, 1e7), nineQuarters(-1e7, 1e7, 100),
			"The company made a net loss of Rs 4.00 crore in the four quarters to Q1 2083/84.",
		},
		{"profit, one quarter alone", profit, Story{}, oneQuarter(5), NeedsHistory},
		{
			"a small loss in the fiscal year", profit, profitYears(-20000, 1e7), oneQuarter(5),
			"The company made a net loss of Rs 0.002 crore in FY 2082/83.",
		},
		{"no profit", profit, profitYears(0, 1e7), oneQuarter(5), "The company made no net profit in FY 2082/83."},
		{"profit, too old", profit, profitYears(1e7, 1e7), late, NeedsHistory},

		{"profit grew", profitGrowth, Story{}, nineQuarters(2e7, 1e7, 100), ""},
		{
			"profit fell over four quarters", profitGrowth,
			Story{},
			nineQuarters(1e7, 2.5e7, 100),
			"Net profit fell to Rs 4.00 crore in the four quarters to Q1 2083/84 from Rs 10.00 crore in the four quarters to Q1 2082/83.",
		},
		{
			"smaller loss", profitGrowth, profitYears(-1e7, -2e7), oneQuarter(5),
			"Net loss narrowed to Rs 1.00 crore in FY 2082/83 from Rs 2.00 crore in FY 2081/82, and is still a loss.",
		},
		{
			"profit fell under the rounding", profitGrowth, profitYears(10010000, 10020000), oneQuarter(5),
			"Net profit fell to Rs 1.001 crore in FY 2082/83 from Rs 1.002 crore in FY 2081/82.",
		},
		{
			"profit equal", profitGrowth, profitYears(1e7, 1e7), oneQuarter(5),
			"Net profit in FY 2082/83 was Rs 1.00 crore, the same as in FY 2081/82.",
		},
		{
			"loss equal", profitGrowth, profitYears(-1e7, -1e7), oneQuarter(5),
			"Net loss in FY 2082/83 was Rs 1.00 crore, the same as in FY 2081/82.",
		},
		{
			"loss to nothing", profitGrowth, profitYears(0, -1e7), oneQuarter(5),
			"Net profit in FY 2082/83 was zero, after a net loss of Rs 1.00 crore in FY 2081/82.",
		},
		{
			"profit to loss", profitGrowth, profitYears(-20000, 1e7), oneQuarter(5),
			"Net profit of Rs 1.000 crore in FY 2081/82 turned to a net loss of Rs 0.002 crore in FY 2082/83.",
		},
		{
			"loss widened", profitGrowth, profitYears(-3e7, -1e7), oneQuarter(5),
			"Net loss widened to Rs 3.00 crore in FY 2082/83 from Rs 1.00 crore in FY 2081/82.",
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

		{"roe holds on the line", returnOnEquity, Story{}, nineQuarters(2.5e7, 1e7, 100), ""},
		{
			"roe", returnOnEquity,
			Story{},
			nineQuarters(1e7, 1e7, 100),
			"Return on equity is 4.00% (four quarters to Q1 2083/84), below the 10% line.",
		},
		{
			"roe, the fiscal year and not the annualized quarter", returnOnEquity, equityYear(8, 100), oneQuarter(40),
			"Return on equity is 8.00% (FY 2082/83), below the 10% line.",
		},
		{
			"roe, just under", returnOnEquity, equityYear(9.999, 100), oneQuarter(5),
			"Return on equity is 9.999% (FY 2082/83), below the 10% line.",
		},
		{
			"roe, a loss", returnOnEquity, equityYear(-5, 100), oneQuarter(5),
			"Return on equity is -5.00% (FY 2082/83), below the 10% line.",
		},
		{
			"roe, negative book value", returnOnEquity,
			Story{},
			nineQuarters(1e7, 1e7, -8.22),
			"Book value per share is below zero, at Rs -8.22 (Q1 2083/84), so there is no equity to earn a return on.",
		},

		{"dividend, newest year pending", dividendRecord, pendingYears(1, true, true, true), four, ""},
		{"dividend, two years pending", dividendRecord, pendingYears(2, true, true, true, true), four, NeedsHistory},
		{
			"dividend, a year without beats an unrecorded one", dividendRecord, pendingYears(2, true, false), four,
			"No cash or bonus dividend was paid for FY 2079/80.",
		},
		{"dividend, a year missing", dividendRecord, dividendYears(true, true), four, NeedsHistory},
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
			"book value fell in spite of bonuses", bookValueGrowth, withBonus(bookYears(150, 231)), four,
			"Book value per share fell to Rs 199.65 in FY 2082/83 from Rs 231.00 in FY 2079/80, counting the bonus shares since (Rs 150.00 as filed).",
		},
		{"book value, held up by bonuses", bookValueGrowth, withBonus(bookYears(200, 231)), four, ""},
		{
			"book value equal", bookValueGrowth, bookYears(100, 100), four,
			"Book value per share was Rs 100.00 in FY 2082/83, the same as in FY 2079/80.",
		},

		{
			"npl", nonPerformingLoans,
			Story{},
			npl(6.65, "Q2", "2082/83"),
			"Non-performing loans were 6.65% of total loans in Q2 2082/83, above the 5% line. A lender at 5% or more is rated C at best.",
		},
		{
			"npl, on the line", nonPerformingLoans,
			Story{},
			npl(5, "Q1", "2083/84"),
			"Non-performing loans were 5.00% of total loans in Q1 2083/84, at the 5% line. A lender at 5% or more is rated C at best.",
		},
		{
			"capital ratio", capitalRatio,
			Story{},
			npl(4, "Q1", "2083/84"),
			"The capital ratio was 0.00% in Q1 2083/84, below Nepal Rastra Bank's minimum of 11%.",
		},
		{
			"paid-up capital", paidUpCapital,
			Story{},
			paidUp("Non Life Insurance", 184.89e7),
			"Paid-up capital is Rs 184.89 crore (Q1 2083/84), below the legal minimum of Rs 250.00 crore.",
		},
		{
			"face value", faceValue,
			Story{},
			nineQuarters(1e7, 1e7, 77.73),
			"Book value per share is Rs 77.73 (Q1 2083/84), below the face value of Rs 100.",
		},
	} {
		want, finding := Watch, tc.want
		switch tc.want {
		case "":
			want = Holds
		case NeedsHistory:
			want, finding = NeedsHistory, ""
		}
		if v, got := tc.eval(tc.s, tc.in); v != want || got != finding {
			t.Errorf("%s:\n got %s %q\nwant %s %q", tc.name, v, got, want, finding)
		}
	}
}
