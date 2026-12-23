package worker

import (
	"testing"

	"github.com/voidarchive/ntx/internal/nepse"
)

// Rows are filings as NEPSE published them, newest first, up to 2026-12-23.
func slip(fy, q string, eps, pe, book, paidUp, profit float64) nepse.Fundamental {
	return nepse.Fundamental{
		FiscalYear:    fy,
		Quarter:       q,
		EPS:           eps,
		PERatio:       pe,
		BookValue:     book,
		PaidUpCapital: paidUp,
		ProfitAmount:  profit,
	}
}

func TestNormalizeFundamentalsSlips(t *testing.T) {
	const q1, q2, q3, q4 = "First Quarter", "Second Quarter", "Third Quarter", "Fourth Quarter"
	tests := []struct {
		name          string
		listedCapital float64
		in            []nepse.Fundamental
		want          map[int]nepse.Fundamental // rows that change; every other stays as filed
	}{
		{
			"CHCL profit ten times high", 9484989200,
			[]nepse.Fundamental{
				slip("2025-2026", q3, 6.42, 22.01, 121, 9484989200, 456995100),
				slip("2025-2026", q2, 8.39, 56, 120.86, 9484989200, 398059370),
				slip("2025-2026", q1, 9.38, 51.63, 132.45, 8782396920, 2058418200),
				slip("2024-2025", q4, 7.74, 60.7, 130.59, 8782396920, 679599760),
				slip("2024-2025", q3, 7.71, 64.9, 128.61, 8782396920, 507896660),
			},
			map[int]nepse.Fundamental{2: slip("2025-2026", q1, 9.38, 51.63, 132.45, 8782396920, 205841820)},
		},
		{
			"RURU profit ten times low", 624054700,
			[]nepse.Fundamental{
				slip("2026-2027", q1, 19.49, 31.5, 133.69, 624054424, 30408031),
				slip("2025-2026", q4, 10.4, 59.42, 128.82, 624054424, 6490918),
				slip("2025-2026", q3, 13.25, 49.57, 128.34, 624054424, 62031673),
				slip("2025-2026", q2, 18.89, 35.34, 145.43, 567322030, 52731282),
			},
			map[int]nepse.Fundamental{1: slip("2025-2026", q4, 10.4, 59.42, 128.82, 624054424, 64909180)},
		},
		{
			"GMFIL profit ten times off, but no loss around it to say which way", 1012176000,
			[]nepse.Fundamental{
				slip("2025-2026", q3, 6, 79.33, 164.7, 1012176000, 45567000),
				slip("2025-2026", q2, 3.33, 139.3, 164.67, 1012176000, 16848000),
				slip("2025-2026", q1, -3.04, -137.5, 157.35, 1012176000, -3076600),
				slip("2024-2025", "", 2, 214, 161, 1012176000, 23832186),
				slip("2024-2025", q4, 2.76, 182.9, 153.63, 1012176000, 27958000),
			},
			map[int]nepse.Fundamental{2: slip("2025-2026", q1, -3.04, -137.5, 157.35, 1012176000, 0)},
		},
		{
			"UPPER paid-up ten times low in the two newest filings", 21180000000,
			[]nepse.Fundamental{
				slip("2026-2027", q1, 7.82, 24.69, 52.3, 2118000000, 1655937328.58),
				slip("2025-2026", q4, 4.37, 43.76, 44.48, 2118000000, 925566000),
				slip("2025-2026", q3, 1.35, 160.7, 46.69, 21180000000, 286757593),
				slip("2025-2026", q2, 4.71, 37, 50.04, 21180000000, 996539153),
				slip("2025-2026", q1, 7.91, 22.2, 53.25, 21180000000, 1674689000),
			},
			map[int]nepse.Fundamental{
				0: slip("2026-2027", q1, 7.82, 24.69, 52.3, 21180000000, 1655937328.58),
				1: slip("2025-2026", q4, 4.37, 43.76, 44.48, 21180000000, 925566000),
			},
		},
		{
			"RHPL paid-up ten times high beside a real slide into losses", 6842100000,
			[]nepse.Fundamental{
				slip("2025-2026", q3, -18.12, -16.28, 70.04, 6842100000, -1239653000),
				slip("2025-2026", q2, -15.81, -17.08, 72.34, 6842100000, -1081474000),
				slip("2025-2026", q1, -9.55, -27.47, 77.52, 68421000000, -653354000),
				slip("2024-2025", q4, -7.12, -47.2, 87.3, 6842100000, -487234000),
				slip("2024-2025", q2, -0.88, -497.6, 93.98, 6842100000, -30183000),
			},
			map[int]nepse.Fundamental{2: slip("2025-2026", q1, -9.55, -27.47, 77.52, 6842100000, -653354000)},
		},
		{
			"GUFL EPS typed without its decimal point", 867993800,
			[]nepse.Fundamental{
				slip("2025-2026", q1, -19.55, -24.25, 133.48, 867993800, -42415131),
				slip("2024-2025", "", -1399, -41.71, 144.28, 867993800, -121463247),
				slip("2024-2025", q4, -14.68, -39.77, 141.75, 867993800, -127394548),
			},
			nil,
		},
		{
			"PMLI book value in the newest filing", 5307793920,
			[]nepse.Fundamental{
				slip("2025-2026", q3, 6.91, 69.76, 1215.6, 5307793920, 275070861),
				slip("2025-2026", q2, 5.02, 97.67, 113.02, 5103648000, 69384698),
				slip("2025-2026", q1, 5, 90.44, 116.56, 5103648000, 63777905),
			},
			map[int]nepse.Fundamental{0: slip("2025-2026", q3, 6.91, 69.76, 121.56, 5307793920, 275070861)},
		},
		{
			"SIFC book value wrong by no power of ten", 0,
			[]nepse.Fundamental{
				slip("2024-2025", q3, 3, 180, 140.3, 1e9, 22500000),
				slip("2024-2025", q2, 2.83, 199.85, 987.45, 1e9, 14160362),
				slip("2024-2025", q1, 3, 180, 138.8, 1e9, 7500000),
				slip("2023-2024", q4, 3, 180, 136.7, 1e9, 30000000),
			},
			map[int]nepse.Fundamental{1: slip("2024-2025", q2, 2.83, 199.85, 0, 1e9, 14160362)},
		},
		{
			"SMPDA EPS and book value in each other's column", 700858345,
			[]nepse.Fundamental{
				slip("2024-2025", q4, 11.46, 90.69, 150.08, 700858345, 80331085.94),
				slip("2024-2025", q3, 153.98, 47.67, 20.37, 700858345, 107058739.13),
				slip("2024-2025", q2, 17.61, 53.26, 150.1, 700858345, 61717600.88),
				slip("2024-2025", q1, 0.12, 8045.83, 139.85, 700858345, 206663.05),
			},
			map[int]nepse.Fundamental{1: slip("2024-2025", q3, 20.37, 47.67, 153.98, 700858345, 107058739.13)},
		},
		{
			"SWBBL PE and book value in each other's column", 0,
			[]nepse.Fundamental{
				slip("2025-2026", q1, 13.7, 57.01, 227.88, 1656625000, 57880294),
				slip("2024-2025", "", 25.93, 225.17, 33.99, 1656625000, 411530729),
				slip("2024-2025", q4, 27.89, 31.6, 227.05, 1656625000, 442674530),
			},
			map[int]nepse.Fundamental{1: slip("2024-2025", "", 25.93, 33.99, 225.17, 1656625000, 411530729)},
		},
		{
			"ADBL files book value two ways by turns", 0,
			[]nepse.Fundamental{
				slip("2025-2026", q4, 16.11, 14.38, 2896.61, 19738231090, 3948524657),
				slip("2025-2026", q3, 10.71, 29.43, 228.78, 19738231090, 2133686408),
				slip("2025-2026", q2, 9.89, 30.33, 2703.32, 19738231090, 707426589),
				slip("2024-2025", q4, 27.63, 11.84, 2574.79, 19287936300, 4154475792),
				slip("2024-2025", q2, 11.47, 24.97, 217.73, 19287936300, 1347764678),
				slip("2024-2025", q1, 3.25, 73.17, 2410.39, 18884386078, 190923036),
				slip("2023-2024", "", 19.12, 15.38, 268.66, 19287936300, 2897487801),
			},
			nil,
		},
		{
			"DHPL equity wearing away", 0,
			[]nepse.Fundamental{
				slip("2024-2025", q1, 0, 0, 10.45, 264e6, 6980507),
				slip("2023-2024", q2, 0, 0, -3.42, 264e6, -14339675),
				slip("2023-2024", q1, 0, 0, 1.11, 264e6, 0),
				slip("2022-2023", q4, 0, 0, 1.11, 264e6, -38244401),
				slip("2022-2023", q3, 0, 0, 6.73, 264e6, 0),
				slip("2022-2023", q2, 0, 0, 12.69, 264e6, -7886000),
			},
			nil,
		},
		{
			"CHCL profit all but gone in a bad quarter", 9484989200,
			[]nepse.Fundamental{
				slip("2026-2027", q1, 0.39, 870, 123.36, 9484989200, 9173740),
				slip("2025-2026", q4, 7.59, 64.2, 123.9, 9484989200, 720059200),
				slip("2025-2026", q3, 6.42, 22.01, 121, 9484989200, 456995100),
			},
			nil,
		},
		{
			"SHL shares have a par of Rs 10, so nothing says which figure to trust", 1175152540,
			[]nepse.Fundamental{
				slip("2025-2026", "", 6.65, 73.6, 28.7, 1175152540, 781500000),
				slip("2025-2026", q4, 6.48, 75.58, 28.52, 1175152540, 761106092),
			},
			map[int]nepse.Fundamental{
				0: slip("2025-2026", "", 6.65, 73.6, 28.7, 1175152540, 0),
				1: slip("2025-2026", q4, 6.48, 75.58, 28.52, 1175152540, 0),
			},
		},
	}
	for _, tt := range tests {
		got := normalizeFundamentals(tt.in, tt.listedCapital)
		for i, filed := range tt.in {
			want, changes := tt.want[i]
			if !changes {
				want = filed
			}
			if !near(got[i].EPS, want.EPS) || !near(got[i].PERatio, want.PERatio) ||
				!near(got[i].BookValue, want.BookValue) ||
				!near(got[i].PaidUpCapital, want.PaidUpCapital) ||
				!near(got[i].ProfitAmount, want.ProfitAmount) {
				t.Errorf("%s: row %d\n got %+v\nwant %+v", tt.name, i, got[i], want)
			}
		}
	}
}
