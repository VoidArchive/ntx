package worker

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/voidarchive/ntx/internal/fiscal"
	"github.com/voidarchive/ntx/internal/nepse"
)

// parValue is the face value of a NEPSE share in rupees.
const parValue = 100

// normalizeFundamentals keeps one filing per period, puts profit and
// paid-up capital in rupees and book value per share. NEPSE sends no unit: companies type their figures
// in rupees, thousands, lakh or crore, and the feed lists re-filings newest
// first. Paid-up is anchored on capitalAnchor; profit on EPS x shares, times
// quarter/4 unless the company does not annualize. A decade shift is a
// unit error, a 2-3x gap is NEPSE's loose annualization, and the gap between is
// unresolvable, so that profit is dropped rather than guessed. One figure ten
// times off the rest of the company's filings: slips.go. listedCapital is
// the company's listed shares at par, 0 when unknown.
func normalizeFundamentals(rows []nepse.Fundamental, listedCapital float64) []nepse.Fundamental {
	out := onePerPeriod(rows)
	anchor := capitalAnchor(out, listedCapital)
	for i := range out {
		if r := &out[i]; r.PaidUpCapital > 0 {
			r.PaidUpCapital = rescale(r.PaidUpCapital, anchor, 10)
		}
	}
	ordered := byPeriod(out)
	fixPaidUpSlips(ordered, listedCapital)
	bookValuesPerShare(out)
	fixBookValueSlips(ordered)

	plainEPS := unannualizedEPS(out)
	var slips []*nepse.Fundamental
	for i := range out {
		if r := &out[i]; tenfoldProfit(*r, plainEPS) != 0 {
			slips = append(slips, r)
		} else {
			r.ProfitAmount = profitInRupees(*r, plainEPS)
		}
	}
	fixProfitSlips(ordered, slips, plainEPS)
	return out
}

// profitInRupees is 0 when the filed profit cannot be resolved, and the profit as
// filed when there is nothing to judge it by.
func profitInRupees(r nepse.Fundamental, plainEPS bool) float64 {
	q, err := fiscal.ParseQuarter(r.Quarter)
	expect := r.EPS * (r.PaidUpCapital / parValue)
	if q != fiscal.Annual && !plainEPS {
		expect *= float64(q) / 4
	}
	if err != nil || r.PaidUpCapital <= 0 || r.ProfitAmount*expect <= 0 {
		return r.ProfitAmount
	}
	profit := math.Abs(r.ProfitAmount)
	off := ratio(profit, math.Abs(expect))
	switch {
	case off <= 10:
		return r.ProfitAmount
	case off < math.Sqrt(1000):
		return 0
	case profit > math.Abs(expect) && profit <= 10*r.PaidUpCapital:
		// A plausible profit decades above its EPS: the EPS is the odd figure
		// (ANLB filed it as a fraction of par), so the profit stays as filed.
		return r.ProfitAmount
	}
	fixed := rescale(r.ProfitAmount, expect, 1)
	if math.Abs(fixed) > 5*r.PaidUpCapital {
		return r.ProfitAmount // the EPS is the odd figure here too (GUFL filed -13.99 as -1399)
	}
	return fixed
}

// maxBookValue is far above any real book value per share (the highest filed is
// about Rs 6,500); a larger figure is something else.
const maxBookValue = 1e5

// bookValuesPerShare repairs book values that cannot be per share. One on the
// scale of the paid-up capital is total equity (NIMB files it that way) and is
// divided by the shares. Any other is a slipped decimal: it takes the power of
// ten that puts it near the company's median, or 0 when none clearly does.
func bookValuesPerShare(rows []nepse.Fundamental) {
	var usable []float64
	var odd []*nepse.Fundamental
	for i := range rows {
		r := &rows[i]
		if math.Abs(r.BookValue) > maxBookValue {
			if perShare := r.BookValue / (r.PaidUpCapital / parValue); r.PaidUpCapital > 0 && math.Abs(perShare) >= 10 {
				r.BookValue = perShare
			} else {
				odd = append(odd, r)
				continue
			}
		}
		if r.BookValue > 0 {
			usable = append(usable, r.BookValue)
		}
	}
	slices.Sort(usable)
	for _, r := range odd {
		if len(usable) == 0 {
			r.BookValue = 0
			continue
		}
		median := usable[len(usable)/2]
		r.BookValue = rescale(r.BookValue, median, 1)
		if ratio(math.Abs(r.BookValue), median) > 2 {
			r.BookValue = 0
		}
	}
}

// onePerPeriod keeps the first, so newest, filing of each period. A filing
// published before its labelled period ended was labelled a year too late: it
// moves to the year before, unless that period has a filing of its own.
func onePerPeriod(rows []nepse.Fundamental) []nepse.Fundamental {
	type key struct{ fy, q string }
	seen := map[key]bool{}
	var out, early []nepse.Fundamental
	keep := func(r nepse.Fundamental) {
		if k := (key{r.FiscalYear, r.Quarter}); !seen[k] {
			seen[k] = true
			out = append(out, r)
		}
	}
	for _, r := range rows {
		if publishedEarly(r) {
			early = append(early, r)
			continue
		}
		keep(r)
	}
	for _, r := range early {
		year, err := fiscal.ParseFilingYear(r.FiscalYearNp, r.FiscalYear)
		if err != nil {
			continue
		}
		year--
		r.FiscalYear = fmt.Sprintf("%d-%d", year-57, year-56) // the Gregorian span of a BS year
		if r.FiscalYearNp != "" {
			r.FiscalYearNp = fmt.Sprintf("%d-%d", year, year+1)
		}
		if !publishedEarly(r) {
			keep(r)
		}
	}
	return out
}

// publishedEarly is false when the filing has no date or its period cannot be
// placed: without both there is nothing to say the label is wrong.
func publishedEarly(r nepse.Fundamental) bool {
	published, err := time.Parse(time.DateOnly, r.PublishedAt[:min(len(r.PublishedAt), len(time.DateOnly))])
	if err != nil {
		return false
	}
	year, err := fiscal.ParseFilingYear(r.FiscalYearNp, r.FiscalYear)
	if err != nil {
		return false
	}
	q, err := fiscal.ParseQuarter(r.Quarter)
	if err != nil {
		return false
	}
	if q == fiscal.Annual {
		q = fiscal.Q4
	}
	end, err := fiscal.QuarterEnd(year, q)
	return err == nil && published.Before(end)
}

// capitalAnchor is a paid-up capital known to be in rupees, to an order of
// magnitude: the median of the figures too large to be in thousands. A company
// too small to have one falls back to its listed shares at par, then to the
// median of whatever it filed. 0 when it filed no capital at all.
func capitalAnchor(rows []nepse.Fundamental, listedCapital float64) float64 {
	var all, large []float64
	for _, r := range rows {
		if r.PaidUpCapital > 0 {
			all = append(all, r.PaidUpCapital)
		}
		if r.PaidUpCapital >= 1e8 {
			large = append(large, r.PaidUpCapital)
		}
	}
	if len(large) == 0 && listedCapital > 0 {
		return listedCapital
	}
	if len(large) == 0 {
		large = all
	}
	if len(large) == 0 {
		return 0
	}
	slices.Sort(large)
	return large[len(large)/2]
}

// unannualizedEPS reports whether the company's Q1-Q3 profits mostly equal EPS x
// shares: UNL and most small hydropower companies do not annualize.
func unannualizedEPS(rows []nepse.Fundamental) bool {
	votes := 0
	for _, r := range rows {
		q, err := fiscal.ParseQuarter(r.Quarter)
		if err != nil || q == fiscal.Annual || q == fiscal.Q4 {
			continue
		}
		whole := r.EPS * (r.PaidUpCapital / parValue)
		if r.ProfitAmount == 0 || whole == 0 || (r.ProfitAmount < 0) != (whole < 0) {
			continue
		}
		profit := math.Abs(r.ProfitAmount)
		whole = math.Abs(whole)
		if ratio(profit, whole) > 10 {
			continue // a unit error says nothing about the basis
		}
		if ratio(profit, whole) < ratio(profit, whole*float64(q)/4) {
			votes++
		} else {
			votes--
		}
	}
	return votes > 0
}

// rescale multiplies v by the power of ten that lands it nearest ref, when it
// is more than tolerance away.
func rescale(v, ref, tolerance float64) float64 {
	if ratio(math.Abs(v), math.Abs(ref)) <= tolerance {
		return v
	}
	return v * math.Pow(10, math.Round(math.Log10(math.Abs(ref)/math.Abs(v))))
}

func ratio(a, b float64) float64 { return math.Max(a/b, b/a) }
