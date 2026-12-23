package worker

import (
	"cmp"
	"math"
	"slices"

	"github.com/voidarchive/ntx/internal/fiscal"
	"github.com/voidarchive/ntx/internal/nepse"
)

// A slip is one figure of a filing typed a digit off, or in its neighbour's
// column. It is corrected only when the gap is a clean power of ten and the
// company's other filings agree with the corrected figure. One that is plainly
// wrong without such a witness becomes 0, stored as not recorded. Anything
// else, a collapse or a jump included, stays as filed.

const (
	// capitalGrowth is how far a bonus or rights issue moves paid-up capital between filings.
	capitalGrowth = 1.35
	// steadyBook is how far book value per share moves between filings of an ordinary company.
	steadyBook = 1.25
	// oddBook is a distance from the filings on both sides that no real change makes and undoes.
	oddBook = 5
	// profitSpread is how far a year's worth of profit may sit from the filings around it.
	profitSpread = 3
)

func byPeriod(rows []nepse.Fundamental) []*nepse.Fundamental {
	ordered := make([]*nepse.Fundamental, len(rows))
	for i := range rows {
		ordered[i] = &rows[i]
	}
	slices.SortStableFunc(ordered, func(a, b *nepse.Fundamental) int {
		return cmp.Or(cmp.Compare(a.FiscalYear, b.FiscalYear), cmp.Compare(yearShare(*a), yearShare(*b)),
			cmp.Compare(len(b.Quarter), len(a.Quarter))) // the annual report, "", follows Q4
	})
	return ordered
}

// yearShare is the part of the fiscal year a filing covers: q/4, 1 for an annual report.
func yearShare(r nepse.Fundamental) float64 {
	q, err := fiscal.ParseQuarter(r.Quarter)
	if err != nil || q == fiscal.Annual {
		return 1
	}
	return float64(q) / 4
}

// around returns the nearest positive value before and after ordered[i], 0 where there is none.
func around(ordered []*nepse.Fundamental, i int, value func(*nepse.Fundamental) float64) (before, after float64) {
	for k := i - 1; k >= 0 && before <= 0; k-- {
		before = value(ordered[k])
	}
	for k := i + 1; k < len(ordered) && after <= 0; k++ {
		after = value(ordered[k])
	}
	return max(before, 0), max(after, 0)
}

// within is false when either figure is missing or not positive.
func within(a, b, tolerance float64) bool { return a > 0 && b > 0 && ratio(a, b) <= tolerance }

// fixPaidUpSlips runs oldest first, so a run of slips is each judged by a corrected
// filing. The witness is the next filing, the shares listed now, or the row's own profit.
func fixPaidUpSlips(ordered []*nepse.Fundamental, listedCapital float64) {
	for i, r := range ordered {
		before, after := around(ordered, i, func(f *nepse.Fundamental) float64 { return f.PaidUpCapital })
		ref := cmp.Or(before, after)
		if r.PaidUpCapital <= 0 || ref == 0 {
			continue
		}
		fixed := rescale(r.PaidUpCapital, ref, 1)
		if fixed == r.PaidUpCapital || !within(fixed, ref, capitalGrowth) {
			continue
		}
		whole := r.EPS * fixed / parValue
		earned := within(r.ProfitAmount/whole, 1, 1.05) || within(r.ProfitAmount/whole, yearShare(*r), 1.05)
		if (before > 0 && within(fixed, after, capitalGrowth)) || within(fixed, listedCapital, capitalGrowth) ||
			earned {
			r.PaidUpCapital = fixed
		}
	}
}

// usualBook returns a row's book value when it is near the company's median, else
// 0. It is nil for a company that files two kinds of figure (ADBL, about 230 and
// 2,600 by turns) and so has no usual one.
func usualBook(ordered []*nepse.Fundamental) func(*nepse.Fundamental) float64 {
	var all []float64
	for _, r := range ordered {
		if r.BookValue > 0 {
			all = append(all, r.BookValue)
		}
	}
	if len(all) == 0 {
		return nil
	}
	slices.Sort(all)
	median := all[len(all)/2]
	usual := func(r *nepse.Fundamental) float64 {
		if within(r.BookValue, median, 3) {
			return r.BookValue
		}
		return 0
	}
	odd := 0
	for _, r := range ordered {
		if r.BookValue > 0 && usual(r) == 0 {
			odd++
		}
	}
	if 3*odd > len(all) {
		return nil
	}
	return usual
}

// fixBookValueSlips judges each book value by the nearest usual ones.
func fixBookValueSlips(ordered []*nepse.Fundamental) {
	usual := usualBook(ordered)
	if usual == nil {
		return
	}
	for i, r := range ordered {
		before, after := around(ordered, i, usual)
		if r.BookValue <= 0 || before == 0 || within(r.BookValue, before, oddBook) ||
			within(r.BookValue, after, oddBook) ||
			confirmsBook(ordered[i-1], r) ||
			(i+1 < len(ordered) && confirmsBook(ordered[i+1], r)) ||
			swapColumns(ordered, i, before, after) {
			continue
		}
		r.BookValue = settleBook(r, before, after)
	}
}

// settleBook is the book value to store for a row far off the usual ones before and
// after it: corrected, 0 or as filed. after is 0 for the newest filing.
func settleBook(r *nepse.Fundamental, before, after float64) float64 {
	fixed := rescale(r.BookValue, before, 1)
	agrees := within(fixed, before, 1.15) && (after == 0 || within(fixed, after, 1.15))
	switch {
	case after == 0 && r.BookValue < before:
		return r.BookValue // the fall may be real
	case agrees && r.BookValue != math.Abs(r.EPS): // equal: the EPS typed twice
		return fixed
	case within(before, after, 2):
		return 0
	}
	return r.BookValue
}

// confirmsBook reports whether the next filing over agrees, or is under water:
// equity really is near zero (DHPL).
func confirmsBook(neighbour, r *nepse.Fundamental) bool {
	return neighbour.BookValue < 0 || within(neighbour.BookValue, r.BookValue, 3)
}

// swapColumns puts back a book value filed in the EPS or the PE column, when PE x
// EPS then gives the share price that the filings around it give.
func swapColumns(ordered []*nepse.Fundamental, i int, bookBefore, bookAfter float64) bool {
	r := ordered[i]
	before, after := around(ordered, i, func(f *nepse.Fundamental) float64 { return f.PERatio * f.EPS })
	isPrice := func(v float64) bool { return within(v, before, 1.5) || within(v, after, 1.5) }
	isBook := func(v float64) bool { return within(v, bookBefore, steadyBook) || within(v, bookAfter, steadyBook) }
	switch {
	case isBook(r.EPS) && isPrice(r.PERatio*r.BookValue):
		r.EPS, r.BookValue = r.BookValue, r.EPS
	case isBook(r.PERatio) && isPrice(r.EPS*r.BookValue):
		r.PERatio, r.BookValue = r.BookValue, r.PERatio
	default:
		return false
	}
	return true
}

// tenfoldProfit is the profit moved by the one digit that separates it from EPS x
// shares, 0 when no single digit does. The company's own EPS basis may be off by a
// rounded EPS; the other basis has to match closely.
func tenfoldProfit(r nepse.Fundamental, plainEPS bool) float64 {
	whole := r.EPS * (r.PaidUpCapital / parValue)
	if r.ProfitAmount*whole <= 0 {
		return 0
	}
	for _, fixed := range []float64{r.ProfitAmount / 10, r.ProfitAmount * 10} {
		plain, scaled := ratio(fixed, whole), ratio(fixed, whole*yearShare(r))
		if plainEPS {
			plain, scaled = scaled, plain
		}
		if scaled <= 1.1 || plain <= cleanProfit {
			return fixed
		}
	}
	return 0
}

// cleanProfit is the most that rounding moves an EPS of a few rupees.
const cleanProfit = 1.02

// fixProfitSlips settles the rows whose profit is ten times off its EPS. EPS and
// profit cannot both be right, and the profits filed around the row say which is.
func fixProfitSlips(ordered, slips []*nepse.Fundamental, plainEPS bool) {
	// Judge every row before changing one: a slip is no witness for another.
	fixed := make([]float64, len(slips))
	for n, r := range slips {
		tenfold := tenfoldProfit(*r, plainEPS)
		whole := math.Abs(r.EPS * (r.PaidUpCapital / parValue))
		clean := min(ratio(math.Abs(tenfold), whole), ratio(math.Abs(tenfold), whole*yearShare(*r))) <= cleanProfit
		switch year := profitAround(ordered, slips, r); {
		case within(tenfold/yearShare(*r)/year, 1, profitSpread) && !within(r.ProfitAmount/yearShare(*r)/year, 1, profitSpread):
			fixed[n] = tenfold
		case !clean:
			fixed[n] = profitInRupees(*r, plainEPS)
		}
	}
	for n, r := range slips {
		r.ProfitAmount = fixed[n]
	}
}

// profitAround is the median size of a year's profit in the two filings either side of r,
// signed as most of them are. NaN, which no figure is within reach of, when there are none.
func profitAround(ordered, slips []*nepse.Fundamental, r *nepse.Fundamental) float64 {
	usable := slices.DeleteFunc(slices.Clone(ordered), func(f *nepse.Fundamental) bool {
		return f != r && (f.ProfitAmount == 0 || slices.Contains(slips, f))
	})
	at := slices.Index(usable, r)
	var sizes []float64
	losses := 0
	for k := max(0, at-2); k < min(len(usable), at+3); k++ {
		if k == at {
			continue
		}
		v := usable[k].ProfitAmount / yearShare(*usable[k])
		sizes = append(sizes, math.Abs(v))
		if v < 0 {
			losses++
		}
	}
	if len(sizes) == 0 {
		return math.NaN()
	}
	slices.Sort(sizes)
	median := math.Sqrt(sizes[(len(sizes)-1)/2] * sizes[len(sizes)/2])
	if losses*2 == len(sizes) {
		return math.Copysign(median, r.ProfitAmount)
	}
	if losses*2 > len(sizes) {
		return -median
	}
	return median
}
