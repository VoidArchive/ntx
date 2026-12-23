package story

import (
	"testing"

	"github.com/voidarchive/ntx/internal/database/sqlc"
)

func TestLenderHealth(t *testing.T) {
	row := func(id int64, status, year, quarter string, npl, car float64) sqlc.ListSectorLenderMetricsRow {
		return sqlc.ListSectorLenderMetricsRow{
			CompanyID: id, Status: status, FiscalYear: year, Quarter: quarter, NplPercent: npl, CarPercent: car,
			PublishedDate: "2026-11-27", SourceUrl: "https://www.nrb.org.np/x",
		}
	}
	rows := []sqlc.ListSectorLenderMetricsRow{
		row(1, "A", "2083/84", "Q1", 4, 12),
		row(2, "A", "2083/84", "Q1", 8, 11),
		row(3, "D", "2083/84", "Q1", 90, -50),
		row(1, "A", "2082/83", "Q4", 3, 13),
		row(4, "A", "2082/83", "Q4", 5, 15),
	}
	h := lenderHealth(rows, 1)
	if h.GetPeriod() != "Q1 2083/84" || h.GetNplPercent() != 4 || h.GetCarPercent() != 12 ||
		h.GetPublishedDate() != "2026-11-27" || h.GetSourceUrl() != "https://www.nrb.org.np/x" {
		t.Errorf("newest row = %v", h)
	}
	// The delisted lender and the other quarter stay out.
	if n, c := h.GetNplSector(), h.GetCarSector(); n.GetMedian() != 6 || n.GetCount() != 2 || c.GetMedian() != 11.5 {
		t.Errorf("medians = %v, %v", n, c)
	}
	// A lender NRB last covered a quarter earlier is compared at that quarter.
	if h := lenderHealth(rows, 4); h.GetPeriod() != "Q4 2082/83" || h.GetNplSector().GetMedian() != 4 {
		t.Errorf("older row = %v", h)
	}
	if h := lenderHealth(rows, 9); h != nil {
		t.Errorf("no row should be unset, got %v", h)
	}
}

func TestNonPerformingLoans(t *testing.T) {
	// NABIL's latest filed quarter is Q1 2083/84.
	for _, tc := range []struct {
		name, year, quarter string
		id                  int64
		npl                 float64
		want                string
	}{
		{"below the line", "2083/84", "Q1", nabil.ID, 4.99, Holds},
		{"on the line", "2083/84", "Q1", nabil.ID, 5, Watch},
		{"two quarters behind", "2082/83", "Q3", nabil.ID, 4, Holds},
		{"three quarters behind", "2082/83", "Q2", nabil.ID, 4, NeedsHistory},
		{"high and three quarters behind", "2082/83", "Q2", nabil.ID, 6, Watch},
		{"ahead of the filings", "2083/84", "Q2", nabil.ID, 4, Holds},
		{"another lender's row", "2083/84", "Q1", 1, 4, NeedsHistory},
	} {
		in := nabilFull()
		in.LenderMetrics = []sqlc.ListSectorLenderMetricsRow{
			{CompanyID: tc.id, FiscalYear: tc.year, Quarter: tc.quarter, NplPercent: tc.npl},
		}
		if got := verdict(Build(in), "Non-performing loans"); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
	// No filed quarter to measure the lag against.
	in := Input{Company: nabil, LenderMetrics: []sqlc.ListSectorLenderMetricsRow{
		{CompanyID: nabil.ID, FiscalYear: "2083/84", Quarter: "Q1", NplPercent: 1},
	}}
	if got := verdict(Build(in), "Non-performing loans"); got != NeedsHistory {
		t.Errorf("no filings: got %q", got)
	}
}

func TestBadLoansCapTheLetter(t *testing.T) {
	for _, tc := range []struct {
		others int // of ten other checks, how many hold
		npl    string
		want   string
		capped bool
	}{
		{10, Holds, "A", false},
		{10, Watch, "C", true},
		{7, Watch, "C", true},
		{3, Watch, "D", false},
		{5, Watch, "C", false},
		{10, NeedsHistory, "B", false},
	} {
		checks := []Check{{Name: nplCheck, Verdict: tc.npl}}
		for i := range 10 {
			v, _ := verdictOf(i < tc.others, "")
			checks = append(checks, Check{Verdict: v})
		}
		r := rating(checks)
		if r.Letter != tc.want {
			t.Errorf("%d others hold, npl %s: got %q, want %q", tc.others, tc.npl, r.Letter, tc.want)
		}
		// 5 of 11 is a C and 3 of 11 a D with or without the cap, so neither has a reason.
		reason := ""
		if tc.capped {
			reason = "Held at C: NPL 6.49%, Q4 2082/83, is at or above 5%."
		}
		npl := map[string]float64{Watch: 6.49}[tc.npl]
		if got := CapReason(r, npl, "Q4 2082/83"); got != reason {
			t.Errorf("%d others hold, npl %s: reason %q, want %q", tc.others, tc.npl, got, reason)
		}
	}
}
