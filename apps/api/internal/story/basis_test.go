package story

import (
	"math"
	"slices"
	"testing"

	"github.com/voidarchive/ntx/internal/database/sqlc"
	"github.com/voidarchive/ntx/internal/fiscal"
)

// Rows captured from ~/.local/share/ntx/market.db on 2026-12-23. The profit
// column is as filed: quarter-only for UNL, NLIC and part of EBL.
var (
	unlRows = []fixtureRow{
		{"2023-2024", "First Quarter", 600, 16.2, 5337, 92070000, 552489286.29},
		{"2023-2024", "Second Quarter", 457, 19.24, 4214, 92070000, 421024621},
		{"2023-2024", "Third Quarter", 528, 18.37, 3162, 92070000, 486122846},
		{"2023-2024", "Fourth Quarter", 559, 22.07, 5285, 92070000, 514532008},
		{"2023-2024", "", 2123, 22, 5264, 92070000, 1955043433},
		{"2025-2026", "First Quarter", 326, 25.53, 6003, 92070000, 299990993},
		{"2025-2026", "Second Quarter", 468, 25.36, 4216, 92070000, 430900000},
		{"2025-2026", "Third Quarter", 495, 25.88, 5117, 92070000, 455306123.98},
		{"2025-2026", "Fourth Quarter", 424, 27.25, 5539, 92070000, 390789957},
		{"2026-2027", "First Quarter", 274, 29.77, 5830, 92070000, 252253954},
	}
	nlicRows = []fixtureRow{
		{"2023-2024", "First Quarter", 7.7, 83.14, 124.72, 8207966554, 157930877},
		{"2023-2024", "Second Quarter", 10.42, 62.86, 128.01, 8207966554, 427737279},
		{"2023-2024", "Third Quarter", 9.8, 61.23, 148.65, 8207966554, 600367545},
		{"2023-2024", "Fourth Quarter", 6.26, 98.88, 129.11, 8207966554, 513982796},
		{"2023-2024", "", 25.94, 23.87, 148.06, 8207966554, 2128824062},
	}
	eblRows = []fixtureRow{
		{"2024-2025", "First Quarter", 34.85, 17.79, 219.01, 11767903880, 1127740252},
		{"2024-2025", "Second Quarter", 32.06, 18.12, 225.79, 12944694268, 947023000},
		{"2024-2025", "Third Quarter", 35.61, 17.02, 234.47, 12944694268, 1382873000},
		{"2024-2025", "Fourth Quarter", 37.99, 18.47, 247.39, 12944694268, 1460529000},
		{"2024-2025", "", 37.39, 18.76, 246.74, 12944694268, 4839903472},
		{"2025-2026", "First Quarter", 36.44, 17.57, 255.69, 12944694268, 1179274000},
		{"2025-2026", "Second Quarter", 30.86, 21.39, 235.15, 13721375924, 2117116000},
		{"2025-2026", "Third Quarter", 32.35, 21.58, 244.27, 13721375924, 1212200000},
		{"2025-2026", "Fourth Quarter", 36.95, 18.81, 256.47, 13721375924, 2486600000},
		{"2025-2026", "", 37.02, 18.77, 256.38, 13721375924, 5079426442},
		{"2026-2027", "First Quarter", 34.78, 20.67, 243.01, 14407444720, 1789598000},
	}
	// Three year-to-date quarters and a Q4 on its own: they sum to the annual by coincidence.
	cfclRows = []fixtureRow{
		{"2022-2023", "First Quarter", 3.95, 77.22, 126.97, 948875459, 9366311},
		{"2022-2023", "Second Quarter", 0.08, 4325, 127.38, 948875459, 399215},
		{"2022-2023", "Third Quarter", 3.35, 95.22, 121.87, 948875459, 23468533},
		{"2022-2023", "Fourth Quarter", 3.66, 107.38, 126.18, 948875459, 10882153},
		{"2022-2023", "", 4.34, 90.55, 126.58, 948875459, 41182317},
	}
)

func TestBases(t *testing.T) {
	type years = map[fiscal.Year]basis
	for _, tc := range []struct {
		name string
		rows []fixtureRow
		want years
	}{
		{
			"UNL carries its basis into years without an annual report", unlRows,
			years{2080: quarterOnly, 2082: quarterOnly, 2083: quarterOnly},
		},
		{"NLIC, though its filed EPS looks annualized", nlicRows, years{2080: quarterOnly}},
		{"EBL mixes both in 2082/83", eblRows, years{2081: quarterOnly, 2082: unclear, 2083: unclear}},
		{"CFCL only sums to the annual by coincidence", cfclRows, years{2079: yearToDate}},
		// Q4 sits up to 20% above the audited annual; 2082/83 on follow.
		{"NABIL", nabilRows, years{
			2076: yearToDate, 2078: yearToDate, 2079: yearToDate, 2080: yearToDate, 2081: yearToDate,
			2082: yearToDate, 2083: yearToDate,
		}},
	} {
		quarters, annual := parse(fundamentals(1, tc.rows))
		got := bases(quarters, annual)
		if len(got) != len(tc.want) {
			t.Errorf("%s: years = %v, want %v", tc.name, got, tc.want)
		}
		for y, b := range tc.want {
			if got[y] != b {
				t.Errorf("%s: %s = %d, want %d", tc.name, y, got[y], b)
			}
		}
	}
}

func TestQuarterOnlyFiler(t *testing.T) {
	s := Build(Input{
		Company:      sqlc.Company{Symbol: "UNL", Sector: "Manufacturing And Processing"},
		Fundamentals: fundamentals(1, unlRows),
		Prices:       []sqlc.Price{price("2026-11-03", 46500)},
		Sector:       Sector{PE: []float64{20, 30}},
	})
	for _, want := range []string{
		"Net profit for Q1 2083/84 was Rs 25.23 crore.",
		"Down 15.9% on Q1 2082/83.",
		// 274 is the quarter's own EPS, so it is not called annualized.
		"EPS was Rs 273.98 for the quarter and Rs 1660.96 over the last four quarters.",
		"PE is 28.00x at Rs 46500.00, against a sector median of 25.00x (2 profitable).",
	} {
		if !slices.Contains(texts(s), want) {
			t.Errorf("want %q in %q", want, texts(s))
		}
	}
	// Nor is a quarter-only Q4's, though a year-to-date one is the whole year.
	q4 := Build(Input{Fundamentals: fundamentals(1, unlRows[:9])})
	if got := claimWith(
		t,
		q4,
		"EPS was",
	).Text; got != "EPS was Rs 424.45 for the quarter and Rs 1712.81 over the last four quarters." {
		t.Errorf("Q4 eps = %q", got)
	}
	// Without an annual report the year is the four quarters, not the Q4 row.
	if fy := s.FiscalYears[0]; math.Abs(*fy.Profit-1576987074) > 1 || math.Abs(*fy.EPS-1712.81) > 0.01 {
		t.Errorf("2082/83 profit %v EPS %v", *fy.Profit, *fy.EPS)
	}
	if verdict(s, "Return on equity") != Holds {
		t.Error("Rs 1,661 on a book value of Rs 5,830 is 28.5%")
	}
	// Its filed PE is not on its filed EPS, so no past price can be read from them.
	if own := s.Strips[0].Own; own.Count != 0 {
		t.Errorf("own PE range = %+v", own)
	}
}

// The mixed year has no quarter-only figures but its first quarter; the newest
// Q1 is priced on its annualized EPS instead of a trailing sum.
func TestUnclearYearIsNotRecorded(t *testing.T) {
	rows := fundamentals(1, eblRows)
	qs, _ := Quarters(Input{Fundamentals: rows})
	var periods []string
	for _, q := range qs {
		periods = append(periods, q.Period)
	}
	want := []string{"Q1 2081/82", "Q2 2081/82", "Q3 2081/82", "Q4 2081/82", "Q1 2082/83", "Q1 2083/84"}
	if !slices.Equal(periods, want) {
		t.Errorf("quarters = %q, want %q", periods, want)
	}
	if e, ok := LatestEarnings(rows); !ok || e != (Earnings{EPS: 34.78, Period: "Q1 2083/84"}) {
		t.Errorf("earnings = %+v, %v", e, ok)
	}
}

// A single quarter's EPS is not a year's, so without four quarters there is no figure to price.
func TestQuarterEPSIsNotPricedAsAYear(t *testing.T) {
	if e, ok := LatestEarnings(fundamentals(1, unlRows[:1])); ok {
		t.Errorf("earnings = %+v", e)
	}
}

func TestDayChange(t *testing.T) {
	for _, tc := range []struct {
		name            string
		close, previous float64
		want            *float64
	}{
		{"BNHC's ex-date", 344.4, 526.2, nil},
		{"a fall to the limit", 85, 100, ptr(-15)},
		{"a rise", 110, 100, ptr(10)},
	} {
		q := quote([]sqlc.Price{price("2026-02-16", tc.close), price("2026-02-12", tc.previous)})
		if tc.want == nil {
			if q.Change != nil || q.ChangePercent != nil {
				t.Errorf("%s: change %v, %v", tc.name, q.Change, q.ChangePercent)
			}
			continue
		}
		if q.Change == nil || q.ChangePercent == nil || math.Abs(*q.ChangePercent-*tc.want) > 1e-9 {
			t.Errorf("%s: change %v, %v", tc.name, q.Change, q.ChangePercent)
		}
	}
}
