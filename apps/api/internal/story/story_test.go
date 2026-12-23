package story

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/voidarchive/ntx/internal/database/sqlc"
	"github.com/voidarchive/ntx/internal/fiscal"
)

func texts(s Story) []string {
	out := make([]string, 0, len(s.Claims))
	for _, c := range s.Claims {
		out = append(out, c.Text)
	}
	return out
}

func claimWith(t *testing.T, s Story, prefix string) Claim {
	t.Helper()
	for _, c := range s.Claims {
		if len(c.Text) >= len(prefix) && c.Text[:len(prefix)] == prefix {
			return c
		}
	}
	t.Fatalf("no claim starting %q in %q", prefix, texts(s))
	return Claim{}
}

func TestNabilStory(t *testing.T) {
	s := Build(Input{
		Company:      nabil,
		Fundamentals: fundamentals(131, nabilRows),
		Prices:       []sqlc.Price{price("2026-11-03", 552.0), price("2026-11-02", 551.0)},
		Sector:       bankSector,
	})
	want := []string{
		"Net profit for Q1 2083/84 was Rs 255.51 crore.",
		"Up 45.4% on Q1 2082/83.",
		"Best Q1 in five years.",
		"EPS was Rs 9.44 for the quarter, Rs 33.89 annualized and Rs 32.17 over the last four quarters.",
		"PE is 17.16x at Rs 552.00, against a sector median of 18.52x (19 profitable).",
		// 19.705 in binary floating point sits just below the half.
		"Its three-year median PE is 18.18x.",
		"PB is 2.36x, against a sector median of 1.56x.",
		"Its three-year median PB is 2.21x.",
	}
	if got := texts(s); !slices.Equal(got, want) {
		t.Fatalf("claims:\n got %q\nwant %q", got, want)
	}
	first := s.Claims[0]
	if first.Kind != "earnings" || first.Value != 2555105000 || first.Unit != "Rs" || first.Period != "Q1 2083/84" ||
		first.Anchor == "" {
		t.Errorf("profit claim = %+v", first)
	}
	if s.LastFiling != "Q1 2083/84" {
		t.Errorf("last filing = %q", s.LastFiling)
	}
	if s.Quote == nil || s.Quote.Close != 552 || s.Quote.Change == nil || *s.Quote.Change != 1 ||
		s.Quote.DateBS != "Kartik 17, 2083" {
		t.Errorf("quote = %+v", s.Quote)
	}
}

// The exchange publishes year-to-date profit; each quarter's own profit is the difference.
func TestQuarterOnlyFromYearToDate(t *testing.T) {
	tests := []struct {
		quarter     string
		profit      float64
		epsSentence string
	}{
		{
			"First Quarter",
			1756991000,
			"EPS was Rs 6.49 for the quarter, Rs 25.49 annualized and Rs 25.24 over the last four quarters.",
		},
		{
			"Second Quarter",
			3002650000,
			"EPS was Rs 11.10 for the quarter, Rs 35.04 annualized and Rs 31.94 over the last four quarters.",
		},
		{
			"Third Quarter",
			2005005000,
			"EPS was Rs 7.41 for the quarter, Rs 33.02 annualized and Rs 32.67 over the last four quarters.",
		},
		{
			"Fourth Quarter",
			1141150000,
			"EPS was Rs 4.22 for the quarter, Rs 28.36 annualized and Rs 29.22 over the last four quarters.",
		},
	}
	for _, tc := range tests {
		t.Run(tc.quarter, func(t *testing.T) {
			s := Build(Input{Company: nabil, Fundamentals: fundamentals(131, asOf(nabilRows, "2025-2026", tc.quarter))})
			if got := claimWith(t, s, "Net profit").Value; math.Abs(got-tc.profit) > 0.5 {
				t.Errorf("quarter-only profit = %.0f, want %.0f", got, tc.profit)
			}
			if got := claimWith(t, s, "EPS was").Text; got != tc.epsSentence {
				t.Errorf("eps = %q, want %q", got, tc.epsSentence)
			}
		})
	}
}

func TestHydroStatesEPSThreeWays(t *testing.T) {
	tests := []struct {
		name    string
		rows    []fixtureRow
		eps     string
		monsoon bool
	}{
		{
			"monsoon quarter is flagged",
			asOf(apiRows, "2025-2026", "First Quarter"),
			"EPS was Rs 4.32 for the quarter, Rs 17.30 annualized, Rs 7.04 for FY 2081/82 and Rs 8.37 over the last four quarters.",
			true,
		},
		{
			"a loss does not overstate the year",
			[]fixtureRow{{"2025-2026", "First Quarter", -4, 0, 100, 1e9, -1e7}},
			"EPS was Rs -1.00 for the quarter and Rs -4.00 annualized.",
			false,
		},
		{
			"year end needs no flag",
			apiRows,
			"EPS was Rs 4.73 for the quarter, Rs 15.06 annualized, Rs 15.06 for FY 2082/83 and Rs 15.06 over the last four quarters.",
			false,
		},
	}
	const flag = "Q1 is the monsoon quarter, so the annualized EPS overstates the year."
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := Build(Input{Company: api, Fundamentals: fundamentals(697, tc.rows)})
			if got := claimWith(t, s, "EPS was").Text; got != tc.eps {
				t.Errorf("eps = %q, want %q", got, tc.eps)
			}
			if got := slices.Contains(texts(s), flag); got != tc.monsoon {
				t.Errorf("monsoon flag = %v, want %v in %q", got, tc.monsoon, texts(s))
			}
		})
	}
}

func TestLossIsStatedAsLoss(t *testing.T) {
	s := Build(Input{Company: api, Fundamentals: fundamentals(697, asOf(apiRows, "2023-2024", "First Quarter"))})
	if got := s.Claims[0].Text; got != "Net loss for Q1 2080/81 was Rs 0.40 crore." {
		t.Errorf("first claim = %q", got)
	}
}

func TestSectorPEExcludesLossMakers(t *testing.T) {
	s := Build(Input{
		Company:      nabil,
		Fundamentals: fundamentals(131, nabilRows),
		Prices:       []sqlc.Price{price("2026-11-03", 552.0)},
		Sector:       bankSector,
	})
	pe, pb := s.Strips[0], s.Strips[1]
	if pe.Ratio != "pe" || pe.Sector.Count != 19 || math.Abs(pe.Sector.Median-18.5185) > 1e-4 || pe.Sector.Low <= 0 {
		t.Errorf("pe strip = %+v", pe)
	}
	if pb.Ratio != "pb" || pb.Sector.Count != 19 {
		t.Errorf("pb strip includes everyone: %+v", pb)
	}
	// Trailing four-quarter EPS 32.17 at Rs 552, against twelve quarters priced the same way.
	if pe.Value == nil || math.Abs(*pe.Value-17.1595) > 1e-3 || pe.Own.Count != 12 ||
		math.Abs(pe.Own.Median-18.1845) > 1e-3 {
		t.Errorf("pe company/own = %v %+v", pe.Value, pe.Own)
	}
}

func TestTooFewFilingsSaysNothing(t *testing.T) {
	s := Build(Input{Company: nabil, Fundamentals: fundamentals(131, nabilRows[:1])})
	if len(s.Claims) != 0 || s.LastFiling != "FY 2076/77" {
		t.Errorf("claims %q, last filing %q", texts(s), s.LastFiling)
	}
}

// No fixture company has a long streak or a loss after a profitable run, so these rows are made up.
func TestStreakAndFirstLoss(t *testing.T) {
	const paid = 1e9
	tests := []struct {
		name string
		rows []fixtureRow
		want string
	}{
		{
			"streak",
			[]fixtureRow{
				{"2021-2022", "First Quarter", 1, 10, 100, paid, 1e7},
				{"2022-2023", "First Quarter", 1, 10, 100, paid, 2e7},
				{"2023-2024", "First Quarter", 1, 10, 100, paid, 3e7},
				{"2024-2025", "First Quarter", 1, 10, 100, paid, 4e7},
			},
			"Third consecutive year-on-year increase in Q1.",
		},
		{
			"first loss",
			[]fixtureRow{
				{"2024-2025", "First Quarter", 1, 10, 100, paid, 1e7},
				{"2024-2025", "Second Quarter", 1, 10, 100, paid, 2e7},
				{"2024-2025", "Third Quarter", 1, 10, 100, paid, 3e7},
				{"2024-2025", "Fourth Quarter", 1, 10, 100, paid, 4e7},
				{"2025-2026", "First Quarter", -1, -10, 100, paid, -1e7},
			},
			"First loss in 4 quarters.",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := Build(Input{Company: nabil, Fundamentals: fundamentals(131, tc.rows)})
			if !slices.Contains(texts(s), tc.want) {
				t.Errorf("want %q in %q", tc.want, texts(s))
			}
		})
	}
}

// A median over fewer than twelve quarters is not three years, so it is not claimed.
func TestShortHistoryClaimsNoThreeYearMedian(t *testing.T) {
	s := Build(Input{
		Company:      nabil,
		Fundamentals: fundamentals(131, asOf(nabilRows, "2024-2025", "First Quarter")),
		Prices:       []sqlc.Price{price("2026-11-03", 552.0)},
		Sector:       bankSector,
	})
	if pe := s.Strips[0]; pe.Own.Count == 0 || pe.Own.Count >= ownQuarters {
		t.Fatalf("fixture should have a short own range, got %+v", pe.Own)
	}
	for _, text := range texts(s) {
		if strings.Contains(text, "three-year median") {
			t.Errorf("claimed %q from %d quarters", text, s.Strips[0].Own.Count)
		}
	}
}

func TestYearOnYearAcrossZero(t *testing.T) {
	claim := func(_, text string, _ float64, _ string) Claim { return Claim{Text: text} }
	for _, tc := range []struct {
		before, now float64
		want        string
	}{
		{9.7e6, -19.2e6, "From a profit of Rs 0.97 crore in Q1 2082/83 to a loss of Rs 1.92 crore."},
		{-9.7e6, 19.2e6, "From a loss of Rs 0.97 crore in Q1 2082/83 to a profit of Rs 1.92 crore."},
		{20e6, 10e6, "Down 50.0% on Q1 2082/83."},
		{-20e6, -10e6, ""},
	} {
		cur := filing{period: period{fiscal.Year(2083), fiscal.Q1}, profit: &tc.now}
		got := ""
		for _, c := range yearOnYear(cur, map[fiscal.Year]float64{cur.year - 1: tc.before}, claim) {
			got += c.Text
		}
		if got != tc.want {
			t.Errorf("%v to %v: got %q, want %q", tc.before, tc.now, got, tc.want)
		}
	}
}
