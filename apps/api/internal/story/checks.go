package story

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/voidarchive/ntx/internal/fiscal"
)

// Verdicts of a Check (GLOSSARY: Check, Holds / Watch). Neither is a recommendation.
const (
	Holds        = "holds"
	Watch        = "watch"
	NeedsHistory = "needs more history"
)

// Axes of the snowflake; each check sits on one, and each is a company page section.
const (
	AxisValue     = "value"
	AxisPast      = "past"
	AxisHealth    = "health"
	AxisDividend  = "dividend"
	AxisOwnership = "ownership"
)

// Check is one published rule and its verdict for this company.
type Check struct {
	Name, Rule, Verdict, Axis string
	Finding                   string // what the figures say when the rule or the verdict alone would not (GLOSSARY: Finding)
}

// cashCeiling is the cash payout rule's threshold, % of the fiscal year's profit.
const cashCeiling = 30

// roeFloor is the return on equity rule's threshold, in percent.
const roeFloor = 15

var rules = []struct {
	name, rule, axis string
	eval             func(Story, Input) (verdict, finding string)
}{
	{"EPS growth", "EPS grew in at least 3 of the last 4 fiscal years and is positive.", AxisPast, epsGrowth},
	{
		"Quarterly profit",
		"Net profit for the latest quarter is above the same quarter last year.",
		AxisPast,
		quarterlyProfit,
	},
	{"PE against its own history", "PE is below its own three-year median.", AxisValue, peOwn},
	{"PB against the sector", "PB is below the sector median.", AxisValue, pbSector},
	{
		DividendRecordCheck,
		"A cash or bonus dividend was paid in each of the last 3 fiscal years.",
		AxisDividend,
		dividendRecord,
	},
	{"Cash payout", "The cash dividend is below 30% of the last fiscal year's profit.", AxisDividend, cashPayout},
	{
		"Promoter holding",
		"The promoter share has not changed in the last 12 months.",
		AxisOwnership,
		promoterHolding,
	},
	{"Book value growth", "Book value per share grew over the last 3 fiscal years.", AxisHealth, bookValueGrowth},
	{"PE against the sector", "PE is below the sector median among profitable companies.", AxisValue, peSector},
	{
		"Return on equity",
		"EPS over the last four quarters is at least 15% of the latest book value per share. Without four quarters in a row, annualized EPS is used.",
		AxisPast,
		returnOnEquity,
	},
}

// Checks evaluates every published rule that applies to the company on the story's own figures.
func Checks(s Story, in Input) []Check {
	out := make([]Check, 0, len(rules))
	for _, r := range rules {
		verdict, finding := r.eval(s, in)
		out = append(out, Check{Name: r.name, Rule: r.rule, Verdict: verdict, Axis: r.axis, Finding: finding})
	}
	// Only a lender has loans to judge; for anyone else the check would read as missing history.
	if IsLender(in.Company.Sector) {
		verdict, finding := nonPerformingLoans(in)
		out = append(out, Check{
			Name:    nplCheck,
			Rule:    "Non-performing loans are below 5% of total loans. A lender at 5% or more is rated C at best.",
			Verdict: verdict,
			Axis:    AxisHealth,
			Finding: finding,
		})
	}
	return out
}

// Rating is one letter for the checks (GLOSSARY: Rating). Holds are counted
// against every published check, so a check without history lowers the letter
// instead of vanishing from it (ADR 0005).
type Rating struct {
	Letter                  string // "" when fewer than minEvaluated checks evaluate
	Holds, Evaluated, Total int32
	CapReason               string // "" unless the NPL cap lowered the letter
}

const minEvaluated = 4

// letterFloors are the share of all checks that hold, in percent, for each letter.
var letterFloors = []struct {
	letter string
	floor  int
}{{"A", 85}, {"B", 60}, {"C", 35}}

// RatingScale explains the letters in words, from the figures the rating itself uses.
func RatingScale() string {
	a, b, c := letterFloors[0], letterFloors[1], letterFloors[2]
	return fmt.Sprintf(
		"%s: %d%% or more of the checks hold, and every check could be evaluated. %s: %d%% or more. "+
			"%s: %d%% or more. D: less than that. "+
			"Unrated: fewer than %d checks could be evaluated. A lender with an NPL of %d%% or more is C at best.",
		a.letter,
		a.floor,
		b.letter,
		b.floor,
		c.letter,
		c.floor,
		minEvaluated,
		nplCeiling,
	)
}

func rating(checks []Check) Rating {
	badLoans := slices.ContainsFunc(checks, func(c Check) bool { return c.Name == nplCheck && c.Verdict == Watch })
	r := Rating{Total: int32(len(checks))} //nolint:gosec // about ten checks
	for _, c := range checks {
		if c.Verdict == NeedsHistory {
			continue
		}
		r.Evaluated++
		if c.Verdict == Holds {
			r.Holds++
		}
	}
	r.Letter = r.letter(badLoans)
	return r
}

func (r Rating) letter(badLoans bool) string {
	if r.Evaluated < minEvaluated {
		return ""
	}
	for _, g := range letterFloors {
		// No other strength makes up for bad loans (ADR 0007).
		if badLoans && (g.letter == "A" || g.letter == "B") {
			continue
		}
		// An A means the whole record was seen.
		if g.letter == "A" && r.Evaluated < r.Total {
			continue
		}
		if int(r.Holds)*100 >= g.floor*int(r.Total) {
			return g.letter
		}
	}
	return "D"
}

// verdictOf pairs the verdict with its finding, which only a Watch keeps.
func verdictOf(ok bool, finding string) (string, string) {
	if ok {
		return Holds, ""
	}
	return Watch, finding
}

// places is the fewest decimals, from two, at which a finding prints a and b
// apart and neither as zero, so rounding never makes its sentence untrue.
func places(a, b float64) int {
	const most = 8 // a rupee is seven decimals of a crore
	p := 2
	for ; p < most; p++ {
		x, y := fmt.Sprintf("%.*f", p, a), fmt.Sprintf("%.*f", p, b)
		vanished := a != 0 && strings.Trim(x, "-0.") == "" || b != 0 && strings.Trim(y, "-0.") == ""
		if !vanished && (x != y || a == b) {
			break
		}
	}
	return p
}

// overLine places a figure that is not below a rule's line, e.g. "above the 30% line".
func overLine(v float64, line int) string {
	if v == float64(line) {
		return fmt.Sprintf("at the %d%% line", line)
	}
	return fmt.Sprintf("above the %d%% line", line)
}

func fiscalYear(y fiscal.Year) string { return period{y, fiscal.Annual}.String() }

// consecutive is the newest n fiscal-year rows, or nil when a year is missing between them.
func consecutive(rows []FiscalYear, n int) []FiscalYear {
	if len(rows) < n {
		return nil
	}
	for i := 1; i < n; i++ {
		if rows[i].Year != rows[i-1].Year-1 {
			return nil
		}
	}
	return rows[:n]
}

func epsGrowth(s Story, _ Input) (string, string) {
	rows := consecutive(s.FiscalYears, 5)
	if rows == nil {
		return NeedsHistory, ""
	}
	rises := 0
	for i := range 4 {
		if rows[i].EPS == nil || rows[i+1].EPS == nil {
			return NeedsHistory, ""
		}
		if *rows[i].EPS > *rows[i+1].EPS {
			rises++
		}
	}
	eps, latest := *rows[0].EPS, fiscalYear(rows[0].Year)
	finding := fmt.Sprintf(
		"EPS grew in %d of the last 4 fiscal years (%s to %s)", rises, fiscalYear(rows[3].Year), latest,
	)
	join := "but"
	if rises < 3 {
		finding += "; the rule needs 3"
		join = "and"
	}
	// A loss that shrank three years running is still a loss.
	if eps < 0 {
		finding += fmt.Sprintf(", %s %s was a loss of Rs %.*f per share", join, latest, places(eps, 0), -eps)
	}
	if eps == 0 {
		finding += fmt.Sprintf(", %s EPS for %s was Rs 0.00", join, latest)
	}
	return verdictOf(rises >= 3 && eps > 0, finding+".")
}

func quarterlyProfit(_ Story, in Input) (string, string) {
	quarters, _ := parse(in.Fundamentals)
	if len(quarters) == 0 || quarters[len(quarters)-1].profit == nil {
		return NeedsHistory, ""
	}
	cur := quarters[len(quarters)-1]
	prev, ok := sameQuarter(cur.quarter, quarters)[cur.year-1]
	if !ok {
		return NeedsHistory, ""
	}
	finding := profitFinding(*cur.profit, prev, cur.period)
	// The rule speaks of a profit, so a smaller loss that holds needs its own words.
	if *cur.profit > prev && *cur.profit < 0 {
		return Holds, finding
	}
	return verdictOf(*cur.profit > prev, finding)
}

// profitFinding words a quarter's profit that is not above the one a year before, or a loss that narrowed.
func profitFinding(cur, prev float64, p period) string {
	before := period{p.year - 1, p.quarter}
	digits := places(cur/1e7, prev/1e7)
	amount := func(rs float64) string { return fmt.Sprintf("Rs %.*f crore", digits, math.Abs(rs)/1e7) }
	word := "profit"
	if cur < 0 {
		word = "loss"
	}
	switch {
	case cur == prev:
		return fmt.Sprintf("Net %s for %s was %s, the same as in %s.", word, p, amount(cur), before)
	case cur >= 0:
		return fmt.Sprintf("Net profit fell to %s in %s from %s in %s.", amount(cur), p, amount(prev), before)
	case prev >= 0:
		return fmt.Sprintf(
			"Net profit of %s in %s turned to a net loss of %s in %s.", amount(prev), before, amount(cur), p,
		)
	case cur > prev:
		return fmt.Sprintf("Net loss narrowed to %s in %s from %s in %s.", amount(cur), p, amount(prev), before)
	default:
		return fmt.Sprintf("Net loss widened to %s in %s from %s in %s.", amount(cur), p, amount(prev), before)
	}
}

// medianFinding words a ratio that is not below a median; basis is the period it is priced on.
func medianFinding(ratio string, value, median float64, whose, basis string) string {
	v, m := fmt.Sprintf("%.2fx", value), fmt.Sprintf("%.2fx", median)
	place := "above"
	if v == m {
		place = "level with"
	}
	return fmt.Sprintf("%s is %s, %s %s median of %s (%s).", ratio, v, place, whose, m, basis)
}

// earningsBasis is the span of the EPS a PE or an ROE rests on (GLOSSARY: Trailing EPS).
func earningsBasis(e Earnings) string {
	if e.Trailing {
		return strings.Replace(e.Period, "4Q", "four quarters", 1)
	}
	return "annualized EPS, " + e.Period
}

// noPE says why earnings that are not above zero leave a company without a PE; "" when they are, or are missing.
func noPE(in Input) string {
	e, ok := LatestEarnings(in.Fundamentals)
	if !ok || e.EPS > 0 {
		return ""
	}
	made := "a loss"
	if e.EPS == 0 {
		made = "no profit"
	}
	if e.Trailing {
		return fmt.Sprintf(
			"No PE: the company made %s over the last four quarters, to %s.",
			made,
			strings.TrimPrefix(e.Period, "4Q to "),
		)
	}
	return fmt.Sprintf("No PE: the company made %s in %s, on annualized EPS.", made, e.Period)
}

func peOwn(s Story, in Input) (string, string) {
	pe := s.Strips[0]
	if pe.Value == nil {
		return NeedsHistory, noPE(in)
	}
	// A median over fewer quarters is not three years.
	if pe.Own.Count < ownQuarters {
		return NeedsHistory, ""
	}
	e, _ := LatestEarnings(in.Fundamentals)
	return verdictOf(
		*pe.Value < pe.Own.Median,
		medianFinding("PE", *pe.Value, pe.Own.Median, "its own three-year", earningsBasis(e)),
	)
}

func peSector(s Story, in Input) (string, string) {
	pe := s.Strips[0]
	if pe.Value == nil {
		return NeedsHistory, noPE(in)
	}
	if pe.Sector.Count == 0 {
		return NeedsHistory, ""
	}
	e, _ := LatestEarnings(in.Fundamentals)
	return verdictOf(
		*pe.Value < pe.Sector.Median,
		medianFinding(
			"PE", *pe.Value, pe.Sector.Median, "the sector", earningsBasis(e)+", profitable companies only",
		),
	)
}

// returnOnEquity uses the EPS every PE is priced on (GLOSSARY: ROE), so a
// monsoon quarter does not stand for a hydro company's year.
func returnOnEquity(_ Story, in Input) (string, string) {
	quarters, _ := parse(in.Fundamentals)
	e, ok := LatestEarnings(in.Fundamentals)
	if !ok {
		return NeedsHistory, ""
	}
	book := quarters[len(quarters)-1].row.BookValue
	if !book.Valid || book.Float64 <= 0 {
		return NeedsHistory, ""
	}
	roe := e.EPS * 100 / book.Float64
	return verdictOf(roe >= roeFloor, fmt.Sprintf(
		"Return on equity is %.*f%% (%s), below the %d%% line.", places(roe, roeFloor), roe, earningsBasis(e), roeFloor,
	))
}

func pbSector(s Story, in Input) (string, string) {
	pb := s.Strips[1]
	if pb.Value == nil || pb.Sector.Count == 0 {
		return NeedsHistory, ""
	}
	quarters, _ := parse(in.Fundamentals)
	return verdictOf(
		*pb.Value < pb.Sector.Median,
		medianFinding("PB", *pb.Value, pb.Sector.Median, "the sector", quarters[len(quarters)-1].String()),
	)
}

// dividendRecord never reads a "not recorded" year as no dividend.
func dividendRecord(s Story, _ Input) (string, string) {
	rows := consecutive(s.FiscalYears, 3)
	if rows == nil {
		return NeedsHistory, ""
	}
	var without []string
	for _, r := range slices.Backward(rows) {
		if r.Payout == "not recorded" {
			return NeedsHistory, ""
		}
		if deref(r.Cash) <= 0 && deref(r.Bonus) <= 0 {
			without = append(without, fiscalYear(r.Year))
		}
	}
	return verdictOf(
		len(without) == 0,
		fmt.Sprintf("No cash or bonus dividend was paid for %s.", sentenceList(without)),
	)
}

func cashPayout(s Story, _ Input) (string, string) {
	if len(s.FiscalYears) == 0 || s.FiscalYears[0].Payout == "not recorded" {
		return NeedsHistory, ""
	}
	last := s.FiscalYears[0]
	share, ok := cashShare(last)
	if !ok {
		return NeedsHistory, ""
	}
	return verdictOf(share < cashCeiling, fmt.Sprintf(
		"The cash dividend was %.*f%% of %s profit, %s.",
		places(share, cashCeiling), share, fiscalYear(last.Year), overLine(share, cashCeiling),
	))
}

// promoterHolding reads the history as the sync writes it: one row per change,
// so the newest row is the last move, or the first recording when there is one row.
func promoterHolding(s Story, in Input) (string, string) {
	if len(s.Ownership) == 0 {
		return NeedsHistory, ""
	}
	cur := s.Ownership[len(s.Ownership)-1]
	newest, err := time.Parse(time.DateOnly, cur.AsOf)
	if err != nil {
		return NeedsHistory, ""
	}
	if !newest.After(in.today().AddDate(-1, 0, 0)) {
		return Holds, ""
	}
	// Recorded for under a year with no change yet: nobody can know.
	if len(s.Ownership) < 2 {
		return NeedsHistory, ""
	}
	share := func(v *float64) string {
		if v == nil {
			return "not recorded"
		}
		return printedShare(v)
	}
	return Watch, fmt.Sprintf(
		"The promoter share changed on %s, within the last 12 months: from %s to %s.",
		cur.AsOf, share(s.Ownership[len(s.Ownership)-2].Promoter), share(cur.Promoter),
	)
}

// bookValueGrowth compares the ends of the page's three-year growth rate, so it
// needs both positive, as compound does.
func bookValueGrowth(s Story, _ Input) (string, string) {
	values := map[fiscal.Year]float64{}
	var newest fiscal.Year
	for _, r := range s.FiscalYears {
		if r.BookValue != nil {
			values[r.Year] = *r.BookValue
			newest = max(newest, r.Year)
		}
	}
	now, before := values[newest], values[newest-3]
	if now <= 0 || before <= 0 {
		return NeedsHistory, ""
	}
	digits := places(now, before)
	finding := fmt.Sprintf(
		"Book value per share fell to Rs %.*f in %s from Rs %.*f in %s.",
		digits, now, fiscalYear(newest), digits, before, fiscalYear(newest-3),
	)
	if now == before {
		finding = fmt.Sprintf(
			"Book value per share was Rs %.*f in %s, the same as in %s.",
			digits, now, fiscalYear(newest), fiscalYear(newest-3),
		)
	}
	return verdictOf(now > before, finding)
}
