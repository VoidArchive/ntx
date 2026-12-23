package story

import (
	"maps"
	"math"
	"slices"

	"github.com/voidarchive/ntx/internal/database/sqlc"
	"github.com/voidarchive/ntx/internal/fiscal"
)

// basis is how a fiscal year's stored quarterly profits are filed. Nothing in
// the feed says which; only the annual report tells them apart (docs/data.md).
type basis int

const (
	yearToDate  basis = iota // the feed's norm: Q2 holds Q1 + Q2
	quarterOnly              // UNL, NLIC, LICN, LEC: each row is its own quarter
	unclear                  // fits neither, in a company that has filed both ways
)

// bases decides each fiscal year's basis. A year without its annual report
// takes the basis of the year before it.
func bases(quarters []filing, annual map[fiscal.Year]sqlc.Fundamental) map[fiscal.Year]basis {
	rows := map[fiscal.Year]map[fiscal.Quarter]sqlc.Fundamental{}
	for y := range annual {
		rows[y] = nil
	}
	for _, f := range quarters {
		if rows[f.year] == nil {
			rows[f.year] = map[fiscal.Quarter]sqlc.Fundamental{}
		}
		rows[f.year][f.quarter] = f.row
	}
	decided := map[fiscal.Year]basis{}
	// A year that fits neither is noise in a company that always files
	// year-to-date, but a guess in one that has filed quarter-only (EBL 2082/83
	// mixes both).
	fallback := yearToDate
	for y, r := range annual {
		b, ok := basisOf(rows[y], r)
		if !ok {
			continue
		}
		decided[y] = b
		if b == quarterOnly {
			fallback = unclear
		}
	}
	out := map[fiscal.Year]basis{}
	current := fallback
	for _, y := range slices.Sorted(maps.Keys(rows)) {
		if b, ok := decided[y]; ok {
			current = b
		} else if _, ok := annual[y]; ok {
			current = fallback
		}
		out[y] = current
	}
	return out
}

// basisOf reads one year against its annual report; false when it fits neither.
// Audits move the year's profit, hence the wide 25%: NLIC's four quarters sum
// to 80% of its 2080/81 annual profit.
func basisOf(rows map[fiscal.Quarter]sqlc.Fundamental, annual sqlc.Fundamental) (basis, bool) {
	const auditGap, epsGap, partOfYear = 0.25, 0.1, 0.6
	year, q4 := annual.ProfitAmount.Float64, rows[fiscal.Q4].ProfitAmount
	if !q4.Valid || year == 0 {
		return unclear, false
	}
	sum, all := 0.0, true
	for q := fiscal.Q1; q <= fiscal.Q4; q++ {
		sum += rows[q].ProfitAmount.Float64
		all = all && rows[q].ProfitAmount.Valid
	}
	if share := q4.Float64 / year; all && near(sum, year, auditGap) && share < partOfYear {
		// By coincidence a year-to-date or half-and-half year can sum to the annual
		// too (CFCL 2079/80, NICL 2081/82, ILBS 2081/82). In a quarter-only year the
		// Q4 EPS restates either the four quarters or Q4's own part of the profit.
		stated := rows[fiscal.Q4].Eps.Float64 * rows[fiscal.Q4].PaidUpCapital.Float64 / parValue
		if near(stated, sum, epsGap) || share > 0 && near(stated, q4.Float64, epsGap) {
			return quarterOnly, true
		}
	}
	return yearToDate, near(q4.Float64, year, auditGap)
}

func near(a, b, tolerance float64) bool { return math.Abs(a-b) <= tolerance*math.Abs(b) }

// fullYear is the year's EPS and profit as its Q4 filing gives them, for a year
// without an annual report; quarters[i] is that Q4.
func fullYear(i int, quarters []filing) (eps, profit *float64) {
	switch f := quarters[i]; f.basis {
	case quarterOnly:
		return trailingAt(i, quarters), trailingProfit(i, quarters)
	case unclear:
		return nil, nil
	default:
		return val(f.row.Eps), val(f.row.ProfitAmount)
	}
}

// annualized is the filed EPS, or nil when the company never scaled it to a
// year: it then equals the filed profit per share (UNL, BHDC). A year-to-date
// Q4 is excepted, being the whole year already.
func (f filing) annualized() *float64 {
	r := f.row
	if !r.Eps.Valid {
		return nil
	}
	if (f.quarter != fiscal.Q4 || f.basis == quarterOnly) && r.ProfitAmount.Valid && r.PaidUpCapital.Float64 > 0 {
		perShare := r.ProfitAmount.Float64 / (r.PaidUpCapital.Float64 / parValue)
		// EPS is filed to two decimals, so small figures need the absolute margin.
		if math.Abs(r.Eps.Float64-perShare) <= max(0.01, 0.01*math.Abs(perShare)) {
			return nil
		}
	}
	return &r.Eps.Float64
}
