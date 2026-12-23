package worker

import (
	"slices"
	"strconv"
	"testing"

	"github.com/voidarchive/ntx/internal/nepse"
)

// Rows are GBIME's filings as NEPSE returned them on 2026-11-09, newest first.
func gbime(fy, q string, profit, paidUp, eps float64) nepse.Fundamental {
	return nepse.Fundamental{FiscalYear: fy, Quarter: q, ProfitAmount: profit, PaidUpCapital: paidUp, EPS: eps}
}

func TestNormalizeFundamentalsRescalesUnitsAndKeepsNewestFiling(t *testing.T) {
	in := []nepse.Fundamental{
		gbime("2026-2027", "First Quarter", 2313800000, 39640486720, 23.35), // rupees
		gbime("2025-2026", "", 6227156000, 38115852615.86, 16.34),           // corrected re-filing, rupees
		gbime("2025-2026", "", 6227156, 38115853, 16.34),                    // first filing, thousands
		gbime("2025-2026", "First Quarter", 1858650, 38115852615, 19.51),    // profit in thousands
		gbime("2022-2023", "Fourth Quarter", 7253455, 3577059, 20.72),       // both in thousands
		gbime("2022-2023", "Third Quarter", 4.36, 357.71, 17.08),            // both in crore
		gbime("2022-2023", "Second Quarter", 2782379221, 35771059655, 18.07),
	}
	got := normalizeFundamentals(in, 0)
	want := []nepse.Fundamental{
		gbime("2026-2027", "First Quarter", 2313800000, 39640486720, 23.35),
		gbime("2025-2026", "", 6227156000, 38115852615.86, 16.34),
		gbime("2025-2026", "First Quarter", 1858650000, 38115852615, 19.51),
		gbime("2022-2023", "Fourth Quarter", 7253455000, 35770590000, 20.72),
		gbime("2022-2023", "Third Quarter", 4360000000, 35771000000, 17.08),
		gbime("2022-2023", "Second Quarter", 2782379221, 35771059655, 18.07),
	}
	if len(got) != len(want) {
		t.Fatalf("got %d rows, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if !near(got[i].ProfitAmount, want[i].ProfitAmount) || !near(got[i].PaidUpCapital, want[i].PaidUpCapital) ||
			got[i].FiscalYear != want[i].FiscalYear ||
			got[i].Quarter != want[i].Quarter {
			t.Errorf("row %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestNormalizeFundamentalsLeavesDoubtfulRowsAlone(t *testing.T) {
	const cap = 36e9 // 360M shares
	in := []nepse.Fundamental{
		gbime("2025-2026", "First Quarter", 500e6, cap, 20),  // 3.6x under EPS: annualisation noise, kept
		gbime("2024-2025", "First Quarter", -100e6, cap, 20), // sign disagrees with EPS, kept
		gbime("2023-2024", "First Quarter", 100e6, cap, 20),  // 18x off: neither noise nor a unit, dropped
		gbime("2022-2023", "First Quarter", 1800e6, cap, 0),  // no EPS, kept
	}
	got := normalizeFundamentals(in, 0)
	wantProfit := []float64{500e6, -100e6, 0, 1800e6}
	for i, w := range wantProfit {
		if !near(got[i].ProfitAmount, w) {
			t.Errorf("row %d profit = %v, want %v", i, got[i].ProfitAmount, w)
		}
	}
}

func TestNormalizeFundamentalsNeedsARupeeAnchor(t *testing.T) {
	in := []nepse.Fundamental{gbime("2025-2026", "First Quarter", 1858650, 38115853, 19.51)}
	if got := normalizeFundamentals(in, 0); got[0].ProfitAmount != 1858650 || got[0].PaidUpCapital != 38115853 {
		t.Errorf("rescaled without an anchor: %+v", got[0])
	}
}

func filing(fy, np, q, published string, profit float64) nepse.Fundamental {
	return nepse.Fundamental{FiscalYear: fy, FiscalYearNp: np, Quarter: q, PublishedAt: published, ProfitAmount: profit}
}

func TestNormalizeFundamentalsRelabelsFilingsFromTheFuture(t *testing.T) {
	in := []nepse.Fundamental{
		filing("2026-2027", "2083-2084", "Fourth Quarter", "2026-07-30", 138238245), // RSDC: really 2025-2026
		filing("2025-2026", "2082-2083", "", "2026-02-06", 21038569.98),             // USLB: 2024-2025 has its own
		filing("2024-2025", "2081-2082", "", "2026-05-05", 43038990),
		filing("2027-2028", "2084-2085", "Fourth Quarter", "2026-07-30", 1), // still early a year back
		filing("2026-2027", "2083-2084", "Second Quarter", "", 2),           // no date, nothing to judge by
	}
	got := normalizeFundamentals(in, 0)
	want := []nepse.Fundamental{
		filing("2024-2025", "2081-2082", "", "2026-05-05", 43038990),
		filing("2026-2027", "2083-2084", "Second Quarter", "", 2),
		filing("2025-2026", "2082-2083", "Fourth Quarter", "2026-07-30", 138238245),
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

// Real rows of the four companies with a paid-up capital under Rs 10 crore, and
// their listed shares at par.
func TestNormalizeFundamentalsSmallCompanies(t *testing.T) {
	tests := []struct {
		symbol        string
		listedCapital float64
		in, want      []nepse.Fundamental
	}{
		{
			"UNL", 92070000, // quarter-only profit, EPS not annualized
			[]nepse.Fundamental{
				gbime("2023-2024", "Third Quarter", 486122846, 92070000, 528),
				gbime("2023-2024", "Second Quarter", 421024621, 92070000, 457),
				gbime("2023-2024", "First Quarter", 552489286.29, 920700, 600), // capital 100x short
				gbime("2022-2023", "", 1834321283, 92070000, 1992),
				gbime("2022-2023", "First Quarter", 3406, 92070000, 370), // profit in lakh
			},
			[]nepse.Fundamental{
				gbime("2023-2024", "Third Quarter", 486122846, 92070000, 528),
				gbime("2023-2024", "Second Quarter", 421024621, 92070000, 457),
				gbime("2023-2024", "First Quarter", 552489286.29, 92070000, 600),
				gbime("2022-2023", "", 1834321283, 92070000, 1992),
				gbime("2022-2023", "First Quarter", 340600000, 92070000, 370),
			},
		},
		{
			"NLO", 100690400, // capital grew 3x; nothing to fix
			[]nepse.Fundamental{
				gbime("2025-2026", "First Quarter", 5864241, 87435240, 27),
				gbime("2022-2023", "Fourth Quarter", 3468340, 48514900, 7.15),
				gbime("2019-2020", "", 9825937, 29753200, 33.02),
			},
			nil,
		},
		{
			"ANLB", 89507200, // the first EPS is a fraction of par, the profit is right
			[]nepse.Fundamental{
				gbime("2024-2025", "First Quarter", -4353448.32, 68571800, -0.064),
				gbime("2024-2025", "Second Quarter", 8431012.2, 78343281.5, 10.76),
				gbime("2023-2024", "Third Quarter", 12705150, 68571800, 34.48),
			},
			nil,
		},
		{
			"SWASTIK", 57750000,
			[]nepse.Fundamental{
				gbime("2025-2026", "First Quarter", 3991366, 57750000, 27.13),
				gbime("2025-2026", "Fourth Quarter", 12191292, 57750000, 28.43),
			},
			nil,
		},
	}
	for _, tt := range tests {
		if tt.want == nil {
			tt.want = slices.Clone(tt.in)
		}
		// 0: a company whose ownership has not synced yet falls back to its own median.
		for _, listed := range []float64{tt.listedCapital, 0} {
			got := normalizeFundamentals(tt.in, listed)
			for i := range tt.want {
				if !near(got[i].ProfitAmount, tt.want[i].ProfitAmount) ||
					!near(got[i].PaidUpCapital, tt.want[i].PaidUpCapital) {
					t.Errorf("%s (listed %v) row %d = %+v, want %+v", tt.symbol, listed, i, got[i], tt.want[i])
				}
			}
		}
	}
}

func TestNormalizeFundamentalsPutsBookValuePerShare(t *testing.T) {
	type row struct{ bookValue, paidUp, want float64 }
	tests := []struct {
		symbol string
		rows   []row
	}{
		{"NIMB", []row{ // total equity since the merger, per share in some quarters before
			{68559040265, 34128594897, 200.8844},
			{68161941426.93, 34128594896.52, 199.7209},
			{27173163731, 14248954500, 190.7029},
			{194.85, 34128594897, 194.85},
		}},
		{"EBL", []row{{227545.53, 9427340209, 227.54553}, {238.33, 12944694268, 238.33}}},
		{"GMFIL", []row{{1704327, 1012176000, 170.4327}, {144.6, 1012176000, 144.6}}},
		{"no power of ten fits", []row{{400000, 1012176000, 0}, {144.6, 1012176000, 144.6}}},
		{"nothing to compare with", []row{{400000, 1012176000, 0}}},
		{"DHPL", []row{{1.11, 264000000, 1.11}, {7.795, 264000000, 7.795}, {-3.42, 264000000, -3.42}}},
		{"OHL", []row{{1.25, 1184494960, 1.25}, {328.17, 1184494960, 328.17}}},
		{"UNL", []row{{5837, 92070000, 5837}, {5337, 920700, 5337}}},
	}
	for _, tt := range tests {
		var in []nepse.Fundamental
		for i, r := range tt.rows {
			in = append(in, nepse.Fundamental{
				FiscalYear: strconv.Itoa(i), BookValue: r.bookValue, PaidUpCapital: r.paidUp,
			})
		}
		for i, got := range normalizeFundamentals(in, 0) {
			if want := tt.rows[i].want; !near(got.BookValue, want) {
				t.Errorf("%s: %v became %v, want %v", tt.symbol, tt.rows[i].bookValue, got.BookValue, want)
			}
		}
	}
}

func near(a, b float64) bool { return a == b || (b != 0 && a/b > 0.999999 && a/b < 1.000001) }
