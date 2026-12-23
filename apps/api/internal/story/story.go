// Package story turns one company's stored rows into the sentences and
// strips its page opens with (ADR 0001). Build is pure: the handler loads
// rows and sector distributions, Build only computes.
//
// Stored quarterly profit is year-to-date for most companies and quarter-only
// for a few, and stored EPS is mostly annualized (docs/data.md); every quarter
// comparison here uses derived quarter-only figures and leaves the rows untouched.
package story

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/voidarchive/ntx/internal/database/sqlc"
	"github.com/voidarchive/ntx/internal/fiscal"
)

// hydroSector is the database's sector string, which differs from the Go sector enum.
const hydroSector = "Hydro Power"

// parValue is NEPSE's face value per share, so shares outstanding = paid-up capital / 100.
const parValue = 100

// ownQuarters is the company's own three-year window, in quarterly rows.
const ownQuarters = 12

// Input is everything Build needs for one company.
type Input struct {
	Company      sqlc.Company
	Fundamentals []sqlc.Fundamental // any order
	Prices       []sqlc.Price       // newest first; the first two give the quote
	CashDividend *float64           // latest fiscal year's cash dividend, % of par; nil without a notice that has figures
	Sector       Sector
	Actions      []sqlc.CorporateAction       // notices, newest submitted first
	Ownership    []sqlc.OwnershipHistory      // oldest first
	Funds        *Funds                       // nil when the web matched none
	Quarterly    map[int64][]sqlc.Fundamental // the sector's quarterly rows by company, for pricing peers
	// The sector's NRB rows, newest first; the company's own is among them.
	LenderMetrics []sqlc.ListSectorLenderMetricsRow
	Today         string // "2026-11-03"; the time-based checks' reference date, now when ""
}

func (in Input) today() time.Time {
	if d, err := time.Parse(time.DateOnly, in.Today); err == nil {
		return d
	}
	return time.Now()
}

// Sector holds one value per company in the sector, from each company's latest
// quarterly row at its latest close. PE is unfiltered; Build drops non-positive earnings.
type Sector struct {
	PE, PB, EPS, Yield []float64
}

// Story is the ordered output for one company.
type Story struct {
	Claims      []Claim
	Strips      []Strip
	LastFiling  string // period of the newest filing, "" when there is none
	Quote       *Quote
	FiscalYears []FiscalYear // newest first
	Growth      []Growth
	Ownership   []Observation // oldest first
	Checks      []Check
	Rating      Rating
}

// Claim is one sentence computed from the rows (GLOSSARY: Claim).
type Claim struct {
	Kind   string // earnings | valuation | payout | ownership | funds | record
	Text   string
	Value  float64
	Unit   string // "Rs", "%", "x", ""
	Period string // "Q1 2083/84" or "FY 2082/83"
	Source string // filing URL, "" when not recorded
	Anchor string // id of the evidence section on the page
}

// Strip places one ratio on the sector's distribution and on its own range.
type Strip struct {
	Ratio  string // pe | pb | eps | yield
	Value  *float64
	Sector Range
	Own    Range
}

// Range is low, median and high over Count values; Count 0 means no data.
type Range struct {
	Low, Median, High float64
	Count             int
}

// Quote is the latest close and its change on the previous trading day.
type Quote struct {
	Close         float64
	Change        *float64
	ChangePercent *float64
	Date, DateBS  string
	Old           bool // from before the market's latest session, so it has no change for that day
}

type period struct {
	year    fiscal.Year
	quarter fiscal.Quarter
}

func (p period) String() string { return p.quarter.String() + " " + p.year.String() }

// rank orders an annual report after the year's Q4.
func (p period) rank() int {
	if p.quarter == fiscal.Annual {
		return int(p.year)*10 + 5
	}
	return int(p.year)*10 + int(p.quarter)
}

type filing struct {
	period
	row    sqlc.Fundamental
	basis  basis
	profit *float64 // quarter-only; nil when it cannot be derived
	eps    *float64 // quarter-only
}

// Build computes the story. A claim whose inputs are missing is omitted.
// Claims run earnings, valuation, payout, ownership, funds.
func Build(in Input) Story {
	s := opening(in)
	s.FiscalYears = fiscalYears(in)
	s.Growth = growth(s.FiscalYears)
	s.Claims = append(s.Claims, payout(s.FiscalYears, in.Actions)...)
	s.Ownership = observations(in.Ownership)
	s.Claims = append(s.Claims, ownership(s.Ownership)...)
	s.Claims = append(s.Claims, funds(in.Funds)...)
	s.Checks = Checks(s, in)
	s.Rating = rating(s.Checks)
	if own := ownMetric(in.LenderMetrics, in.Company.ID); own != nil {
		s.Rating.CapReason = CapReason(s.Rating, own.NplPercent, own.Quarter+" "+own.FiscalYear)
	}
	return s
}

func opening(in Input) Story {
	quarters, annual := parse(in.Fundamentals)
	s := Story{Quote: quote(in.Prices)}
	s.LastFiling = lastFiling(quarters, annual)
	if len(quarters) == 0 {
		s.Strips = strips(in, nil, nil)
		return s
	}
	cur := quarters[len(quarters)-1]
	s.Claims = append(s.Claims, earnings(in.Company, quarters, annual)...)
	s.Strips = strips(in, s.Quote, quarters)
	s.Claims = append(s.Claims, valuation(cur, s.Quote, s.Strips)...)
	return s
}

func parse(rows []sqlc.Fundamental) ([]filing, map[fiscal.Year]sqlc.Fundamental) {
	var quarters []filing
	annual := map[fiscal.Year]sqlc.Fundamental{}
	for _, r := range rows {
		y, err := fiscal.ParseFilingYear(r.FiscalYearNp.String, r.FiscalYear)
		if err != nil {
			continue
		}
		q, err := fiscal.ParseQuarter(r.Quarter)
		if err != nil {
			continue
		}
		if q == fiscal.Annual {
			annual[y] = r
			continue
		}
		quarters = append(quarters, filing{period: period{y, q}, row: r})
	}
	slices.SortFunc(quarters, func(a, b filing) int { return cmp.Compare(a.rank(), b.rank()) })
	deriveQuarterOnly(quarters, annual)
	return quarters, annual
}

// deriveQuarterOnly fills each filing's own-quarter profit and EPS from the
// profits as filed.
func deriveQuarterOnly(quarters []filing, annual map[fiscal.Year]sqlc.Fundamental) {
	byYear := bases(quarters, annual)
	filed := map[period]float64{}
	for _, f := range quarters {
		if f.row.ProfitAmount.Valid {
			filed[f.period] = f.row.ProfitAmount.Float64
		}
	}
	for i := range quarters {
		f := &quarters[i]
		f.basis = byYear[f.year]
		this, ok := filed[f.period]
		// A first quarter is its own year-to-date, so it reads the same on any basis.
		if !ok || f.basis == unclear && f.quarter != fiscal.Q1 {
			continue
		}
		profit := this
		if f.basis == yearToDate && f.quarter != fiscal.Q1 {
			prev, ok := filed[period{f.year, f.quarter - 1}]
			if !ok {
				continue
			}
			profit = this - prev
		}
		f.profit = &profit
		if f.row.PaidUpCapital.Valid && f.row.PaidUpCapital.Float64 > 0 {
			eps := profit / (f.row.PaidUpCapital.Float64 / parValue)
			f.eps = &eps
		}
	}
}

func lastFiling(quarters []filing, annual map[fiscal.Year]sqlc.Fundamental) string {
	var latest *period
	if len(quarters) > 0 {
		latest = &quarters[len(quarters)-1].period
	}
	for y := range annual {
		p := period{y, fiscal.Annual}
		if latest == nil || p.rank() > latest.rank() {
			latest = &p
		}
	}
	if latest == nil {
		return ""
	}
	return latest.String()
}

// maxDayFall is the largest one-session fall, in %, read as a price move. In
// closes from 2025-11 to 2026-11 many falls end at 15.0% and the next is 15.5%. The six beyond (BNHC 34.5%, NRN 21.7%, HPPL, MEN twice,
// SAHAS) are read as bonus or rights ex-dates, which the feed does not date.
// The 0.1 is price rounding. CountBreadth repeats the figure in SQL.
// shortcut: a bonus that takes off less than 15% still reads as a fall; use book-close dates when the feed carries them.
const maxDayFall = 15.1

// DayChange is the percentage change on the previous close, nil when the fall
// is an ex-date adjustment.
func DayChange(close, previous float64) *float64 {
	pct := (close - previous) * 100 / previous
	if pct < -maxDayFall {
		return nil
	}
	return &pct
}

func quote(prices []sqlc.Price) *Quote {
	if len(prices) == 0 || !prices[0].ClosePrice.Valid {
		return nil
	}
	p := prices[0]
	q := &Quote{Close: p.ClosePrice.Float64, Date: p.BusinessDate}
	if d, err := time.Parse(time.DateOnly, p.BusinessDate); err == nil {
		q.DateBS, _ = fiscal.BSDate(d)
	}
	// Backfilled rows have no change columns, so fall back to the previous close.
	if p.ChangeAmount.Valid {
		q.Change = &p.ChangeAmount.Float64
	}
	if q.Change == nil && len(prices) > 1 && prices[1].ClosePrice.Valid {
		change := q.Close - prices[1].ClosePrice.Float64
		q.Change = &change
	}
	if q.Change != nil && q.Close != *q.Change {
		q.ChangePercent = DayChange(q.Close, q.Close-*q.Change)
		if q.ChangePercent == nil {
			q.Change = nil
		}
	}
	return q
}

var numberWords = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}

var ordinals = []string{
	"",
	"first",
	"second",
	"third",
	"fourth",
	"fifth",
	"sixth",
	"seventh",
	"eighth",
	"ninth",
	"tenth",
}

func earnings(c sqlc.Company, quarters []filing, annual map[fiscal.Year]sqlc.Fundamental) []Claim {
	cur := quarters[len(quarters)-1]
	claim := func(kind, text string, value float64, unit string) Claim {
		return Claim{
			Kind:   kind,
			Text:   text,
			Value:  value,
			Unit:   unit,
			Period: cur.String(),
			Source: cur.row.SourceUrl.String,
			Anchor: "earnings",
		}
	}
	var out []Claim

	if cur.profit != nil {
		word := "profit"
		if *cur.profit < 0 {
			word = "loss"
		}
		out = append(
			out,
			claim(
				"earnings",
				fmt.Sprintf("Net %s for %s was Rs %s crore.", word, cur, crore(*cur.profit)),
				*cur.profit,
				"Rs",
			),
		)
		out = append(out, records(cur, quarters, claim)...)
	}

	if cur.eps != nil && cur.row.Eps.Valid {
		annualized := cur.annualized()
		// The exchange's annualized figure first, then the full year for hydro, then
		// the trailing four quarters, which is what every PE here is priced on.
		parts := []string{fmt.Sprintf("Rs %.2f for the quarter", *cur.eps)}
		if annualized != nil {
			parts = append(parts, fmt.Sprintf("Rs %.2f annualized", *annualized))
		}
		fy, fyEPS, ok := lastFullYear(cur.year, quarters, annual)
		if c.Sector == hydroSector && ok {
			parts = append(parts, fmt.Sprintf("Rs %.2f for FY %s", fyEPS, fy))
		}
		if t := trailingAt(len(quarters)-1, quarters); t != nil {
			parts = append(parts, fmt.Sprintf("Rs %.2f over the last four quarters", *t))
		}
		text := "EPS was " + sentenceList(parts) + "."
		out = append(out, claim("earnings", text, *cur.eps, "Rs"))
		if c.Sector == hydroSector && cur.quarter == fiscal.Q1 && annualized != nil && *annualized > 0 {
			out = append(
				out,
				claim(
					"earnings",
					"Q1 is the monsoon quarter, so the annualized EPS overstates the year.",
					*annualized,
					"Rs",
				),
			)
		}
	}
	return out
}

// claimFn builds a claim stamped with the latest quarter's period, source and anchor.
type claimFn func(kind, text string, value float64, unit string) Claim

// records compares the latest quarter-only profit with the same quarter of earlier years.
func records(cur filing, quarters []filing, claim claimFn) []Claim {
	same := sameQuarter(cur.quarter, quarters)
	out := yearOnYear(cur, same, claim)
	out = append(out, best(cur, same, claim)...)
	out = append(out, streak(cur, same, claim)...)
	return append(out, firstLoss(cur, quarters, claim)...)
}

// sameQuarter is each year's quarter-only profit for one quarter.
func sameQuarter(q fiscal.Quarter, quarters []filing) map[fiscal.Year]float64 {
	same := map[fiscal.Year]float64{}
	for _, f := range quarters {
		if f.quarter == q && f.profit != nil {
			same[f.year] = *f.profit
		}
	}
	return same
}

func yearOnYear(cur filing, same map[fiscal.Year]float64, claim claimFn) []Claim {
	prev, ok := same[cur.year-1]
	if !ok {
		return nil
	}
	before := period{cur.year - 1, cur.quarter}
	// A percentage across zero says nothing, so a turn names both figures.
	if prev > 0 && *cur.profit < 0 {
		text := fmt.Sprintf(
			"From a profit of Rs %s crore in %s to a loss of Rs %s crore.",
			crore(prev), before, crore(*cur.profit),
		)
		return []Claim{claim("earnings", text, *cur.profit, "Rs")}
	}
	if prev < 0 && *cur.profit > 0 {
		text := fmt.Sprintf(
			"From a loss of Rs %s crore in %s to a profit of Rs %s crore.",
			crore(prev), before, crore(*cur.profit),
		)
		return []Claim{claim("earnings", text, *cur.profit, "Rs")}
	}
	if prev <= 0 {
		return nil
	}
	change := (*cur.profit - prev) / prev * 100
	dir := "Up"
	if change < 0 {
		dir = "Down"
	}
	text := fmt.Sprintf("%s %.1f%% on %s.", dir, math.Abs(change), before)
	return []Claim{claim("earnings", text, change, "%")}
}

func best(cur filing, same map[fiscal.Year]float64, claim claimFn) []Claim {
	years := 0
	for y := cur.year - 4; y <= cur.year; y++ {
		v, ok := same[y]
		if !ok {
			continue
		}
		if y != cur.year && v >= *cur.profit {
			return nil
		}
		years++
	}
	if years < 3 {
		return nil
	}
	text := fmt.Sprintf("Best %s in %s years.", cur.quarter, numberWords[years])
	return []Claim{claim("record", text, *cur.profit, "Rs")}
}

func streak(cur filing, same map[fiscal.Year]float64, claim claimFn) []Claim {
	n := 0
	for y := cur.year; ; y-- {
		v, ok := same[y]
		prev, okPrev := same[y-1]
		if !ok || !okPrev || v <= prev {
			break
		}
		n++
	}
	if n < 2 {
		return nil
	}
	ordinal := capitalize(ordinals[min(n, len(ordinals)-1)])
	text := fmt.Sprintf("%s consecutive year-on-year increase in %s.", ordinal, cur.quarter)
	return []Claim{claim("record", text, float64(n), "")}
}

func firstLoss(cur filing, quarters []filing, claim claimFn) []Claim {
	if *cur.profit >= 0 {
		return nil
	}
	profitable := 0
	for i := len(quarters) - 2; i >= 0 && quarters[i].profit != nil && *quarters[i].profit > 0; i-- {
		profitable++
	}
	if profitable < 4 {
		return nil
	}
	return []Claim{claim("record", fmt.Sprintf("First loss in %d quarters.", profitable), *cur.profit, "Rs")}
}

// lastFullYear prefers the audited annual EPS, falling back to the year's Q4 row.
func lastFullYear(
	upTo fiscal.Year,
	quarters []filing,
	annual map[fiscal.Year]sqlc.Fundamental,
) (fiscal.Year, float64, bool) {
	q4 := map[fiscal.Year]float64{}
	for i, f := range quarters {
		if f.quarter != fiscal.Q4 {
			continue
		}
		if eps, _ := fullYear(i, quarters); eps != nil {
			q4[f.year] = *eps
		}
	}
	for y := upTo; y >= upTo-10; y-- {
		if r, ok := annual[y]; ok && r.Eps.Valid {
			return y, r.Eps.Float64, true
		}
		if v, ok := q4[y]; ok {
			return y, v, true
		}
	}
	return 0, 0, false
}

func strips(in Input, q *Quote, quarters []filing) []Strip {
	pe, pb, eps, yield := current(in, q, quarters)
	ownPE, ownPB, ownEPS := ownRanges(quarters, ownQuarters)
	if !pricesRecoverable(in.Prices, quarters) {
		ownPE, ownPB = nil, nil
	}
	return []Strip{
		{Ratio: "pe", Value: pe, Sector: Median(Profitable(in.Sector.PE)), Own: Median(ownPE)},
		{Ratio: "pb", Value: pb, Sector: Median(in.Sector.PB), Own: Median(ownPB)},
		{Ratio: "eps", Value: eps, Sector: Median(in.Sector.EPS), Own: Median(ownEPS)},
		// shortcut: no own yield range, it needs a price per fiscal year; add with the fiscal-year rows (#25).
		{Ratio: "yield", Value: yield, Sector: Median(in.Sector.Yield)},
	}
}

// current is this company's PE, PB, EPS and yield at the latest close, computed
// the same way as the sector queries so the strips compare like with like.
func current(in Input, q *Quote, quarters []filing) (pe, pb, eps, yield *float64) {
	if len(quarters) == 0 {
		return nil, nil, nil, nil
	}
	cur := quarters[len(quarters)-1].row
	eps = quarters[len(quarters)-1].annualized()
	if q == nil || q.Close == 0 {
		return nil, nil, eps, nil
	}
	priced := pricedEPS(quarters)
	if priced != nil && *priced > 0 {
		pe = ptr(q.Close / *priced)
	}
	if cur.BookValue.Valid && cur.BookValue.Float64 != 0 {
		pb = ptr(q.Close / cur.BookValue.Float64)
	}
	if in.CashDividend != nil {
		yield = ptr(*in.CashDividend * parValue / q.Close)
	}
	return pe, pb, eps, yield
}

// ownRanges prices the company's own window the way current does. Prices go
// back one year only; the stored PE (price at filing / annualized EPS) gives
// back the price at each filing. A quarter without four consecutive quarters
// behind it is left out of the PE range rather than priced on another basis.
func ownRanges(quarters []filing, window int) (pe, pb, eps []float64) {
	trailing := trailingAt(len(quarters)-1, quarters) != nil
	for i := max(0, len(quarters)-window); i < len(quarters); i++ {
		r := quarters[i].row
		annualized := quarters[i].annualized()
		if annualized != nil {
			eps = append(eps, *annualized)
		}
		if !r.PeRatio.Valid || !r.Eps.Valid {
			continue
		}
		price := r.PeRatio.Float64 * r.Eps.Float64
		if r.BookValue.Valid && r.BookValue.Float64 != 0 {
			pb = append(pb, price/r.BookValue.Float64)
		}
		// The same basis as the current PE: trailing when the latest quarter has it, else as filed.
		if !trailing && annualized != nil && r.PeRatio.Float64 > 0 {
			pe = append(pe, r.PeRatio.Float64)
		}
		if t := trailingAt(i, quarters); trailing && t != nil && *t > 0 && price > 0 {
			pe = append(pe, price/(*t))
		}
	}
	return pe, pb, eps
}

// pricesRecoverable says whether stored PE x stored EPS gives back the price at
// filing. UNL files the quarter's EPS beside a PE on the year's, which reads as
// a quarter of its price: when none of the last four filings comes within half
// to double the latest close, the product is not a price.
func pricesRecoverable(prices []sqlc.Price, quarters []filing) bool {
	if len(prices) == 0 || prices[0].ClosePrice.Float64 <= 0 {
		return true
	}
	seen := false
	for _, f := range quarters[max(0, len(quarters)-trailingQuarters):] {
		price := f.row.PeRatio.Float64 * f.row.Eps.Float64
		if price <= 0 {
			continue
		}
		seen = true
		if ratio := price / prices[0].ClosePrice.Float64; ratio >= 0.5 && ratio <= 2 {
			return true
		}
	}
	return !seen
}

// pricedEPS is the EPS every PE here is priced on: trailing four-quarter when
// four consecutive quarters exist (GLOSSARY: Trailing EPS), else as filed. Nil
// when the filed figure covers less than a year.
func pricedEPS(quarters []filing) *float64 {
	if t := trailingAt(len(quarters)-1, quarters); t != nil {
		return t
	}
	return quarters[len(quarters)-1].annualized()
}

func valuation(cur filing, q *Quote, strips []Strip) []Claim {
	claim := func(text string, value float64, anchor string) Claim {
		return Claim{
			Kind:   "valuation",
			Text:   text,
			Value:  value,
			Unit:   "x",
			Period: cur.String(),
			Source: cur.row.SourceUrl.String,
			Anchor: anchor,
		}
	}
	pe, pb := strips[0], strips[1]
	var out []Claim
	if pe.Value != nil && pe.Sector.Count > 0 {
		out = append(
			out,
			claim(
				fmt.Sprintf(
					"PE is %.2fx at Rs %.2f, against a sector median of %.2fx (%d profitable).",
					*pe.Value,
					q.Close,
					pe.Sector.Median,
					pe.Sector.Count,
				),
				*pe.Value,
				"strip-pe",
			),
		)
	}
	if pe.Value != nil && pe.Own.Count >= ownQuarters {
		out = append(
			out,
			claim(fmt.Sprintf("Its three-year median PE is %.2fx.", pe.Own.Median), pe.Own.Median, "strip-pe"),
		)
	}
	if pb.Value != nil && pb.Sector.Count > 0 {
		out = append(
			out,
			claim(
				fmt.Sprintf("PB is %.2fx, against a sector median of %.2fx.", *pb.Value, pb.Sector.Median),
				*pb.Value,
				"strip-pb",
			),
		)
	}
	if pb.Value != nil && pb.Own.Count >= ownQuarters {
		out = append(
			out,
			claim(fmt.Sprintf("Its three-year median PB is %.2fx.", pb.Own.Median), pb.Own.Median, "strip-pb"),
		)
	}
	return out
}

// Median gives the low, median and high of values; the sector overview shares it.
func Median(values []float64) Range {
	if len(values) == 0 {
		return Range{}
	}
	v := slices.Sorted(slices.Values(values))
	n := len(v)
	median := v[n/2]
	if n%2 == 0 {
		median = (v[n/2-1] + v[n/2]) / 2
	}
	return Range{Low: v[0], Median: median, High: v[n-1], Count: n}
}

// Profitable keeps positive values: PE medians exclude loss-makers.
func Profitable(values []float64) []float64 {
	var out []float64
	for _, v := range values {
		if v > 0 {
			out = append(out, v)
		}
	}
	return out
}

func crore(rs float64) string { return fmt.Sprintf("%.2f", math.Abs(rs)/1e7) }

func ptr(v float64) *float64 { return &v }

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return string(s[0]-'a'+'A') + s[1:]
}
