package story

import (
	"maps"
	"slices"
	"testing"

	"github.com/voidarchive/ntx/internal/database/sqlc"
)

func verdict(s Story, name string) string {
	for _, c := range s.Checks {
		if c.Name == name {
			return c.Verdict
		}
	}
	return "missing"
}

// nabilFull is NABIL as of 2026-11-03 with its notices.
func nabilFull() Input {
	return Input{
		Company:      nabil,
		Fundamentals: fundamentals(131, nabilRows),
		Prices:       []sqlc.Price{price("2026-11-03", 552)},
		Sector:       bankSector,
		Actions:      nabilNotices,
		Today:        "2026-11-03",
	}
}

func TestChecks(t *testing.T) {
	// Only FY 2082/83 filed: no earlier years, quarters or sector to compare with.
	short := Input{Company: nabil, Fundamentals: fundamentals(131, nabilRows[18:22]), Today: "2026-11-03"}
	notRecorded := nabilFull()
	notRecorded.Actions = nil
	cheap := nabilFull()
	cheap.Prices = []sqlc.Price{price("2026-11-03", 300)}
	lowCash := nabilFull()
	lowCash.Actions = []sqlc.CorporateAction{
		notice("2025-2026", 0, 5, 0, ""), notice("2024-2025", 0, 11, 0, ""), notice("2023-2024", 0, 9.5, 0, ""),
	}
	gap := nabilFull()
	gap.Actions = []sqlc.CorporateAction{
		notice("2025-2026", 10, 12.5, 0, ""), notice("2024-2025", 0, 0, 0, ""), notice("2023-2024", 0, 9.5, 0, ""),
	}
	// History rows are changes, so the newest row is the last move or the first recording.
	steady := nabilFull()
	steady.Ownership = []sqlc.OwnershipHistory{observation("2025-10-01", 51, 49)}
	moved := nabilFull()
	moved.Ownership = []sqlc.OwnershipHistory{observation("2025-10-01", 60, 40), observation("2026-05-01", 51, 49)}
	oldMove := nabilFull()
	oldMove.Ownership = []sqlc.OwnershipHistory{observation("2024-01-01", 60, 40), observation("2025-06-01", 51, 49)}
	// A bonus issue stores a new row with more shares and the same split.
	bonus := nabilFull()
	bonus.Ownership = []sqlc.OwnershipHistory{
		observation("2025-10-01", 51, 49),
		observation("2026-05-01", 51.001, 48.999),
	}
	fresh := nabilFull()
	fresh.Ownership = []sqlc.OwnershipHistory{observation("2026-11-01", 51, 49)}
	dear := nabilFull()
	dear.Prices = []sqlc.Price{price("2026-11-03", 1200)}
	// Rs 100 crore in the latest quarter makes trailing EPS 26.42 on a book value of Rs 300: 8.8%.
	poor := nabilFull()
	poor.Fundamentals = fundamentals(131, append(slices.Clone(nabilRows[:22]),
		fixtureRow{"2026-2027", "First Quarter", 14.78, 37, 300, 27056996729.0, 1000000000.0}))
	noBook := nabilFull()
	noBookRows := append([]fixtureRow{}, nabilRows[:22]...)
	noBookRows = append(
		noBookRows,
		fixtureRow{"2026-2027", "First Quarter", 33.89, 16.14, 0, 27056996729.0, 2555105000.0},
	)
	noBook.Fundamentals = fundamentals(131, noBookRows)

	hydro := func(book float64) Input {
		rows := append(
			slices.Clone(apiRows),
			fixtureRow{"2026-2027", "First Quarter", 17, 15, book, 6379724199.0, 271138278.0},
		)
		return Input{Company: api, Fundamentals: fundamentals(697, rows), Today: "2026-11-03"}
	}
	insurer := func(symbol, sector string, paidUp float64) Input {
		return Input{
			Company: sqlc.Company{ID: 1, Symbol: symbol, Sector: sector}, Today: "2026-11-03",
			Fundamentals: fundamentals(1, []fixtureRow{{"2026-2027", "First Quarter", 10, 10, 150, paidUp, 1e7}}),
		}
	}
	capital := func(sector, year, quarter string, car float64) Input {
		in := nabilFull()
		in.Company.Sector = sector
		in.LenderMetrics = []sqlc.ListSectorLenderMetricsRow{
			{CompanyID: nabil.ID, FiscalYear: year, Quarter: quarter, CarPercent: car},
		}
		return in
	}

	tests := []struct {
		check string
		in    Input
		want  string
	}{
		// Rs 870.39 crore over four quarters, against Rs 682.80 crore the year before.
		{"Profit", nabilFull(), Holds},
		{"Profit growth", nabilFull(), Holds},
		// One fiscal year stands for the profit, but has none before it to grow from.
		{"Profit", short, Holds},
		{"Profit growth", short, NeedsHistory},
		// 28.36 for FY 2082/83 against 23.67 for FY 2079/80.
		{"EPS growth", nabilFull(), Holds},
		{"EPS growth", short, NeedsHistory},
		// 17.16x against a three-year median of 18.18x, both on trailing EPS.
		{"PE against its own history", nabilFull(), Holds},
		{"PE against its own history", short, NeedsHistory},
		// 2.36x against a sector median of 1.56x.
		{"PB against the sector", nabilFull(), Watch},
		{"PB against the sector", cheap, Holds},
		{"PB against the sector", short, NeedsHistory},
		// 17.16x against a sector median of 18.52x; at Rs 1,200 it is 37.3x.
		{"PE against the sector", nabilFull(), Holds},
		{"PE against the sector", dear, Watch},
		{"PE against the sector", short, NeedsHistory},
		// Trailing EPS 32.17 on book value 233.90 is 13.8%.
		{"Return on equity", nabilFull(), Holds},
		{"Return on equity", poor, Watch},
		// A blank book value sends it to FY 2082/83: 28.36 on 247.28, 11.5%.
		{"Return on equity", noBook, Holds},
		// One annualized quarter is not a year.
		{"Return on equity", oneQuarter(40), NeedsHistory},
		{"Dividend record", nabilFull(), Holds},
		{"Dividend record", gap, Watch},
		{"Dividend record", notRecorded, NeedsHistory},
		// 42.78% of FY 2082/83 profit.
		{"Cash payout", nabilFull(), Watch},
		{"Cash payout", lowCash, Holds},
		{"Cash payout", notRecorded, NeedsHistory},
		// Today is 2026-11-03: a year without a change holds, a move within the year is watch,
		// and a split first recorded days ago cannot be judged yet.
		{"Promoter holding", steady, Holds},
		{"Promoter holding", oldMove, Holds},
		{"Promoter holding", moved, Watch},
		{"Promoter holding", fresh, NeedsHistory},
		{"Promoter holding", bonus, Holds},
		// 247.28 against 210.00 three years earlier.
		{"Book value growth", nabilFull(), Holds},
		{"Book value growth", short, NeedsHistory},
		{"Book value against face value", hydro(100), Holds},
		{"Book value against face value", hydro(99.99), Watch},
		{"Book value against face value", nabilFull(), "missing"},
		{"Paid-up capital", insurer("NLIC", "Life Insurance", 500e7), Holds},
		{"Paid-up capital", insurer("NLIC", "Life Insurance", 499e7), Watch},
		{"Paid-up capital", insurer("SGIC", "Non Life Insurance", 250e7), Holds},
		{"Paid-up capital", insurer("SGIC", "Non Life Insurance", 249e7), Watch},
		{"Paid-up capital", insurer("CREST", "Life Insurance", 75e7), Holds},
		{"Paid-up capital", insurer("NMIC", "Non Life Insurance", 74e7), Watch},
		{"Paid-up capital", insurer("SGIC", "Non Life Insurance", 0), NeedsHistory},
		{"Paid-up capital", nabilFull(), "missing"},
		{"Capital ratio", capital("Commercial Banks", "2083/84", "Q1", 11), Holds},
		{"Capital ratio", capital("Commercial Banks", "2083/84", "Q1", 10.99), Watch},
		{"Capital ratio", capital("Development Banks", "2083/84", "Q1", 10), Holds},
		{"Capital ratio", capital("Finance", "2083/84", "Q1", 9.99), Watch},
		{"Capital ratio", capital("Microfinance", "2083/84", "Q1", 8), Holds},
		// Three quarters behind: a good figure no longer counts, a low one still stands.
		{"Capital ratio", capital("Finance", "2082/83", "Q2", 12), NeedsHistory},
		{"Capital ratio", capital("Finance", "2082/83", "Q2", 9), Watch},
		{"Capital ratio", nabilFull(), NeedsHistory},
		{"Capital ratio", hydro(100), "missing"},
	}
	for _, tc := range tests {
		s := Build(tc.in)
		if got := verdict(s, tc.check); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.check, got, tc.want)
		}
		for _, c := range s.Checks {
			if (c.Finding != "") != (c.Verdict == Watch) {
				t.Errorf("%s is %q with finding %q", c.Name, c.Verdict, c.Finding)
			}
		}
	}
}

func TestChecksAllPublished(t *testing.T) {
	for _, tc := range []struct {
		sector       string
		counted, all int
	}{
		{"Commercial Banks", 8, 13},
		{"Microfinance", 8, 13},
		{"Life Insurance", 7, 12},
		{"Non Life Insurance", 7, 12},
		{"Hydro Power", 7, 12},
		{"Hotels And Tourism", 6, 11},
	} {
		s := Build(Input{Company: sqlc.Company{Sector: tc.sector}, Today: "2026-11-03"})
		if len(s.Checks) != tc.all || int(s.Rating.Total) != tc.counted {
			t.Errorf(
				"%s: %d checks, %d counted, want %d and %d",
				tc.sector,
				len(s.Checks),
				s.Rating.Total,
				tc.all,
				tc.counted,
			)
		}
	}
	s := Build(nabilFull())
	axes := map[string]int{}
	var extra []string
	for _, c := range s.Checks {
		if c.Name == "" || c.Rule == "" {
			t.Errorf("unnamed check %+v", c)
		}
		axes[c.Axis]++
		if !c.Counts {
			extra = append(extra, c.Name)
		}
	}
	// Every check sits on one snowflake axis; the counts are the page's section chips.
	if want := map[string]int{
		"value":     3,
		"past":      4,
		"health":    3,
		"dividend":  2,
		"ownership": 1,
	}; !maps.Equal(
		axes,
		want,
	) {
		t.Errorf("axes = %v, want %v", axes, want)
	}
	if want := []string{
		"PE against its own history",
		"PE against the sector",
		"PB against the sector",
		"Cash payout",
		"Promoter holding",
	}; !slices.Equal(extra, want) {
		t.Errorf("shown without counting = %q, want %q", extra, want)
	}
}

// letterChecks are n checks that count: some on watch, some unjudged, the rest holding.
func letterChecks(n, watch, unjudged int) []Check {
	out := []Check{{Name: "Cash payout", Verdict: Watch}, {Name: "Promoter holding", Verdict: NeedsHistory}}
	for i := range n {
		v := Holds
		switch {
		case i < watch:
			v = Watch
		case i < watch+unjudged:
			v = NeedsHistory
		}
		out = append(out, Check{Name: numberWords[i], Verdict: v, Counts: true})
	}
	return out
}

func TestRating(t *testing.T) {
	// NABIL on 2026-11-03 with its notices and no NRB row: nothing on watch, NPL and capital ratio unjudged.
	got := Build(nabilFull()).Rating
	if got != (Rating{Letter: "B", Holds: 6, Evaluated: 6, Total: 8}) || got.Coverage() != "6 of 8 checked" {
		t.Errorf("nabil rating = %+v, %q", got, got.Coverage())
	}
	in := nabilFull()
	in.LenderMetrics = []sqlc.ListSectorLenderMetricsRow{
		{CompanyID: nabil.ID, FiscalYear: "2083/84", Quarter: "Q1", NplPercent: 4.06, CarPercent: 11.66},
	}
	if got := Build(in).Rating; got != (Rating{Letter: "A", Holds: 8, Evaluated: 8, Total: 8}) {
		t.Errorf("nabil rating with its NRB row = %+v", got)
	}

	for _, tc := range []struct {
		total, watch, unjudged int
		want                   string
	}{
		{8, 0, 0, "A"},
		{6, 0, 0, "A"},
		{8, 0, 1, "B"},
		{8, 0, 2, "B"},
		{8, 1, 0, "B"},
		{8, 1, 2, "B"},
		{8, 2, 0, "C"},
		{8, 3, 2, "C"},
		{8, 4, 0, "D"},
		{6, 6, 0, "D"},
		{8, 0, 3, ""},
		{8, 5, 3, ""},
	} {
		if got := rating(letterChecks(tc.total, tc.watch, tc.unjudged), nabilFull()).Letter; got != tc.want {
			t.Errorf("%d on watch, %d unjudged of %d: got %q, want %q", tc.watch, tc.unjudged, tc.total, got, tc.want)
		}
	}
}

func TestNotEnoughData(t *testing.T) {
	few := rating(letterChecks(8, 1, 3), nabilFull())
	if want := (Rating{
		Holds: 4, Evaluated: 5, Total: 8, Reason: "3 of 8 checks cannot be judged yet: one, two and three.",
	}); few != want {
		t.Errorf("few checks = %+v, want %+v", few, want)
	}
	on := func(today string) Input {
		in := nabilFull()
		in.Today = today
		return in
	}
	hydro := func(statuses ...string) Input {
		in := Input{Company: api, Fundamentals: fundamentals(697, apiRows), Today: "2026-11-03"}
		for _, s := range statuses {
			in.Plants = append(in.Plants, sqlc.HydroPlant{Status: s})
		}
		return in
	}
	const building = "Every plant recorded for the company is still under construction."
	for _, tc := range []struct {
		name string
		in   Input
		want string
	}{
		{"no filing", Input{Company: nabil}, "No quarterly filing is recorded."},
		// Q4 2083/84 counts as filed 45 days after it ends in mid July 2027; Q1 is then three quarters old.
		{"two quarters behind", on("2027-08-29"), ""},
		{
			"three quarters behind", on("2027-08-31"),
			"The latest quarterly filing is for Q1 2083/84, more than two quarters behind Q4 2083/84, the newest quarter the market has filed.",
		},
		{"all plants under construction", hydro("under_construction", "under_construction"), building},
		{"one plant running", hydro("under_construction", "operating"), ""},
		{"no plant row", hydro(), ""},
	} {
		if got := rating(letterChecks(7, 0, 0), tc.in); got.Reason != tc.want || (got.Letter == "") != (tc.want != "") {
			t.Errorf("%s: got %q %q, want %q", tc.name, got.Letter, got.Reason, tc.want)
		}
	}
}

func TestMarketQuarter(t *testing.T) {
	for today, want := range map[string]struct{ quarter, year string }{
		"2026-12-24": {"Q1 2083/84", "2082/83"},
		"2026-11-03": {"Q4 2082/83", "2082/83"},
		// FY 2083/84 has ended, but nobody has had time to file it.
		"2027-07-20": {"Q3 2083/84", "2082/83"},
	} {
		day := Input{Today: today}.today()
		if q, y := marketQuarter(day).String(), filedYear(day).String(); q != want.quarter || y != want.year {
			t.Errorf("%s: %s and %s, want %v", today, q, y, want)
		}
	}
}

// A loss holds the letter at C when nothing else would.
func TestLossCapsTheLetter(t *testing.T) {
	const finding = "The company made a net loss of Rs 1.00 crore in the four quarters to Q1 2083/84."
	checks := letterChecks(6, 0, 1)
	checks[len(checks)-1] = Check{Name: profitCheck, Verdict: Watch, Finding: finding, Counts: true}
	got := rating(checks, nabilFull())
	if want := "Held at C: the company made a net loss of Rs 1.00 crore in the four quarters to Q1 2083/84."; got.Letter != "C" ||
		got.CapReason != want {
		t.Errorf("one loss: %q %q, want C %q", got.Letter, got.CapReason, want)
	}
	// Three on watch is a C anyway, so nothing was held.
	checks = letterChecks(6, 2, 0)
	checks[len(checks)-1] = Check{Name: profitCheck, Verdict: Watch, Finding: finding, Counts: true}
	if got := rating(checks, nabilFull()); got.Letter != "C" || got.CapReason != "" {
		t.Errorf("a loss among three = %q %q", got.Letter, got.CapReason)
	}
}

func TestNoPEIsALoss(t *testing.T) {
	loss := nabilFull()
	loss.Fundamentals = fundamentals(131, append(slices.Clone(nabilRows[:22]),
		fixtureRow{"2026-2027", "First Quarter", -400, 0, 233.9, 27056996729.0, -27000000000.0}))
	for _, tc := range []struct {
		name string
		in   Input
		want string
	}{
		{"four quarters", loss, "No PE: the company made a loss over the last four quarters, to Q1 2083/84."},
		{"one quarter", oneQuarter(-4), "No PE: the company made a loss in Q1 2083/84, on annualized EPS."},
		{"no profit", oneQuarter(0), "No PE: the company made no profit in Q1 2083/84, on annualized EPS."},
		{"a profit without a price", oneQuarter(4), ""},
	} {
		for _, c := range Build(tc.in).Checks {
			if c.Axis != AxisValue || c.Name == "PB against the sector" {
				continue
			}
			if c.Verdict != NeedsHistory || c.Finding != tc.want {
				t.Errorf("%s, %s: got %q %q, want %q", tc.name, c.Name, c.Verdict, c.Finding, tc.want)
			}
		}
	}
}

func TestRatingScale(t *testing.T) {
	want := "Quality reads the company's own results, not its price. A: every check could be judged and none is on watch. " +
		"B: one is on watch, or none is but not every check could be judged. C: two or three are on watch. D: four or more. " +
		"C at best: a lender with an NPL of 5% or more, or a loss over the last four quarters. " +
		"Not enough data: three or more checks could not be judged, the latest filing is more than two quarters behind, " +
		"or a hydro company has no plant running yet. Price takes the median of PE and PB, each over the sector median and the company's own three-year median: low at 0.80 times or less, high at 1.25 times or more, fair between."
	if got := RatingScale(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
