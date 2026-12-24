package story

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/voidarchive/ntx/internal/database/sqlc"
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
	Counts                    bool   // whether the check counts towards the Quality letter (ADR 0008)
}

// cashCeiling is the cash payout rule's threshold, % of the fiscal year's profit.
const cashCeiling = 30

// roeFloor is the return on equity rule's threshold, in percent.
const roeFloor = 10

// profitCheck names the one check besides NPL that also caps the letter.
const profitCheck = "Profit"

type rule struct {
	name, rule, axis string
	eval             func(Story, Input) (verdict, finding string)
}

// quality are the checks behind every company's letter (ADR 0008).
var quality = []rule{
	{profitCheck, "Net profit over the last four quarters is above zero.", AxisPast, profit},
	{
		"Profit growth",
		"Net profit over the last four quarters is above that of the four quarters before, and above zero.",
		AxisPast,
		profitGrowth,
	},
	{
		"EPS growth",
		"EPS for the last full fiscal year is above that of 3 fiscal years earlier, counting bonus shares, and above zero.",
		AxisPast,
		epsGrowth,
	},
	{
		"Return on equity",
		"EPS over the last four quarters is at least 10% of the latest book value per share. Without four quarters in a row, the last full fiscal year is used.",
		AxisPast,
		returnOnEquity,
	},
	{
		"Book value growth",
		"Book value per share is above that of 3 fiscal years earlier, counting bonus shares.",
		AxisHealth,
		bookValueGrowth,
	},
	{
		DividendRecordCheck,
		"A cash or bonus dividend was paid for each of the last 3 fiscal years. A newest year still waiting for its dividend decision is left out.",
		AxisDividend,
		dividendRecord,
	},
}

// shown are the checks on the page that say nothing about Quality.
var shown = []rule{
	{"PE against its own history", "PE is below its own three-year median.", AxisValue, peOwn},
	{"PE against the sector", "PE is below the sector median among profitable companies.", AxisValue, peSector},
	{"PB against the sector", "PB is below the sector median.", AxisValue, pbSector},
	{"Cash payout", "The cash dividend is below 30% of the last fiscal year's profit.", AxisDividend, cashPayout},
	{
		"Promoter holding",
		"The promoter share has not changed in the last 12 months.",
		AxisOwnership,
		promoterHolding,
	},
}

// sectorRules are the quality checks only this company's sector has; for anyone
// else they would read as missing history.
func sectorRules(c sqlc.Company) []rule {
	var out []rule
	if IsLender(c.Sector) {
		out = append(out, rule{
			nplCheck,
			"Non-performing loans are below 5% of total loans. A lender at 5% or more is rated C at best.",
			AxisHealth,
			nonPerformingLoans,
		})
	}
	if floor, ok := capitalFloors[c.Sector]; ok {
		out = append(out, rule{
			"Capital ratio",
			fmt.Sprintf("The capital ratio is at or above Nepal Rastra Bank's minimum for the class, %d%%.", floor),
			AxisHealth,
			capitalRatio,
		})
	}
	if floor := paidUpFloor(c); floor > 0 {
		out = append(out, rule{
			"Paid-up capital",
			fmt.Sprintf("Paid-up capital is at or above the legal minimum, Rs %s crore.", crore(floor)),
			AxisHealth,
			paidUpCapital,
		})
	}
	if c.Sector == hydroSector {
		out = append(out, rule{
			"Book value against face value",
			"Book value per share is at least the face value of Rs 100.",
			AxisHealth,
			faceValue,
		})
	}
	return out
}

// Checks evaluates every published rule that applies to the company on the story's own
// figures, the ones that count towards the letter first.
func Checks(s Story, in Input) []Check {
	var out []Check
	add := func(rules []rule, counts bool) {
		for _, r := range rules {
			verdict, finding := r.eval(s, in)
			out = append(
				out,
				Check{Name: r.name, Rule: r.rule, Verdict: verdict, Axis: r.axis, Finding: finding, Counts: counts},
			)
		}
	}
	add(quality, true)
	add(sectorRules(in.Company), true)
	add(shown, false)
	return out
}

// Rating is the Quality letter (GLOSSARY: Quality) and its coverage, over the checks that
// count towards it. Unjudged checks are left out of the letter, up to maxUnjudged (ADR 0008).
type Rating struct {
	Letter                  string // "" when there is not enough data
	Holds, Evaluated, Total int32
	Reason                  string // why there is no letter; "" with one
	CapReason               string // "" unless a cap lowered the letter
}

// Coverage says how many of the checks behind the letter could be judged; "" without any.
func (r Rating) Coverage() string {
	if r.Total == 0 {
		return ""
	}
	return fmt.Sprintf("%d of %d checked", r.Evaluated, r.Total)
}

// maxUnjudged is how many checks may lack history before there is no letter.
const maxUnjudged = 2

// filingMaxLag is how many quarters a company's latest filing may trail the market's.
const filingMaxLag = 2

// filingLag is how many days after a quarter ends the market counts as having filed it:
// of the 252 companies with a Q1 2083/84 filing, 249 had it out within 45 days.
const filingLag = 45

// RatingScale explains the letters in words, the same for every company.
func RatingScale() string {
	return fmt.Sprintf(
		"Quality reads the company's own results, not its price. "+
			"A: every check could be judged and none is on watch. "+
			"B: one is on watch, or none is but not every check could be judged. "+
			"C: two or three are on watch. D: four or more. "+
			"C at best: a lender with an NPL of %d%% or more, or a loss over the last four quarters. "+
			"Not enough data: %s or more checks could not be judged, the latest filing is more than %s quarters behind, "+
			"or a hydro company has no plant running yet. "+
			"Price takes the median of PE and PB, each over the sector median and the company's own three-year median: "+
			"low at %.2f times or less, high at %.2f times or more, fair between.",
		nplCeiling, numberWords[maxUnjudged+1], numberWords[filingMaxLag], lowPrice, highPrice,
	)
}

func rating(checks []Check, in Input) Rating {
	var r Rating
	var unjudged []string
	for _, c := range checks {
		if !c.Counts {
			continue
		}
		r.Total++
		if c.Verdict == NeedsHistory {
			unjudged = append(unjudged, c.Name)
			continue
		}
		r.Evaluated++
		if c.Verdict == Holds {
			r.Holds++
		}
	}
	if r.Reason = notEnoughData(in, unjudged, r.Total); r.Reason != "" {
		return r
	}
	switch watch := r.Evaluated - r.Holds; {
	case watch == 0 && len(unjudged) == 0:
		r.Letter = "A"
	case watch <= 1:
		r.Letter = "B"
	case watch <= 3:
		r.Letter = "C"
	default:
		r.Letter = "D"
	}
	if r.Letter == "A" || r.Letter == "B" {
		if r.CapReason = capReason(checks, in); r.CapReason != "" {
			r.Letter = "C"
		}
	}
	return r
}

// notEnoughData says why a company gets no letter; "" when it gets one.
func notEnoughData(in Input, unjudged []string, total int32) string {
	quarters, _ := parse(in.Fundamentals)
	if len(quarters) == 0 {
		return "No quarterly filing is recorded."
	}
	latest, market := quarters[len(quarters)-1].period, marketQuarter(in.today())
	if quartersBetween(latest, market) > filingMaxLag {
		return fmt.Sprintf(
			"The latest quarterly filing is for %s, more than %s quarters behind %s, the newest quarter the market has filed.",
			latest,
			numberWords[filingMaxLag],
			market,
		)
	}
	// A hydro company without a plant row is judged as any other.
	running := func(p sqlc.HydroPlant) bool { return p.Status != "under_construction" }
	if in.Company.Sector == hydroSector && len(in.Plants) > 0 && !slices.ContainsFunc(in.Plants, running) {
		return "Every plant recorded for the company is still under construction."
	}
	if len(unjudged) > maxUnjudged {
		return fmt.Sprintf("%d of %d checks cannot be judged yet: %s.", len(unjudged), total, sentenceList(unjudged))
	}
	return ""
}

// capReason says what holds a letter at C whatever else is good: bad loans (ADR 0007) or a loss.
func capReason(checks []Check, in Input) string {
	for _, c := range checks {
		if c.Verdict != Watch {
			continue
		}
		if c.Name == nplCheck {
			own := ownMetric(in.LenderMetrics, in.Company.ID)
			return fmt.Sprintf(
				"Held at C: NPL %.2f%%, %s %s, is at or above %d%%.",
				own.NplPercent, own.Quarter, own.FiscalYear, nplCeiling,
			)
		}
		if c.Name == profitCheck {
			return "Held at C: " + strings.Replace(c.Finding, "The", "the", 1)
		}
	}
	return ""
}

// marketQuarter is the newest quarter that has been over for filingLag days.
func marketQuarter(today time.Time) period {
	day := today.AddDate(0, 0, -filingLag)
	year, err := fiscal.YearOf(day)
	if err != nil {
		return period{}
	}
	quarter, err := fiscal.QuarterOf(day)
	if err != nil {
		return period{}
	}
	return quartersBack(period{year, quarter}, 1)
}

// filedYear is the newest fiscal year the market has filed in full.
func filedYear(today time.Time) fiscal.Year {
	p := marketQuarter(today)
	if p.quarter == fiscal.Q4 {
		return p.year
	}
	return p.year - 1
}

// quartersBetween counts the quarters from one period to a later one.
func quartersBetween(from, to period) int {
	return 4*int(to.year-from.year) + int(to.quarter-from.quarter)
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

// yearResult is one year's net profit, with the words for the span it covers.
type yearResult struct {
	profit float64
	span   string // "the four quarters to Q1 2083/84" or "FY 2082/83"
}

// yearResults are the newest year's net profit and the year before it, newest first: once over
// four-quarter windows, once over fiscal years. A side stops where a figure is missing. A
// single quarter never stands for a year (ADR 0008).
func yearResults(s Story, in Input) [2][]yearResult {
	var out [2][]yearResult
	quarters, _ := parse(in.Fundamentals)
	for i := len(quarters) - 1; i >= 0 && len(out[0]) < 2; i -= trailingQuarters {
		total := trailingProfit(i, quarters)
		back := trailingQuarters * len(out[0])
		if total == nil || quarters[i].period != quartersBack(quarters[len(quarters)-1].period, back) {
			break
		}
		out[0] = append(out[0], yearResult{*total, "the four quarters to " + quarters[i].String()})
	}
	profits, newest := yearly(s.FiscalYears, func(r FiscalYear) *float64 { return r.Profit })
	if newest < filedYear(in.today()) {
		return out
	}
	for y := newest; y > newest-2; y-- {
		v, ok := profits[y]
		if !ok {
			break
		}
		out[1] = append(out[1], yearResult{v, fiscalYear(y)})
	}
	return out
}

// yearly is one figure by fiscal year, with the newest year that has it.
func yearly(rows []FiscalYear, get func(FiscalYear) *float64) (map[fiscal.Year]float64, fiscal.Year) {
	values := map[fiscal.Year]float64{}
	var newest fiscal.Year
	for _, r := range rows {
		if v := get(r); v != nil {
			values[r.Year] = *v
			newest = max(newest, r.Year)
		}
	}
	return values, newest
}

func profit(s Story, in Input) (string, string) {
	for _, years := range yearResults(s, in) {
		if len(years) == 0 {
			continue
		}
		now := years[0]
		if now.profit == 0 {
			return Watch, fmt.Sprintf("The company made no net profit in %s.", now.span)
		}
		loss := -now.profit / 1e7
		return verdictOf(now.profit > 0, fmt.Sprintf(
			"The company made a net loss of Rs %.*f crore in %s.", places(loss, 0), loss, now.span,
		))
	}
	return NeedsHistory, ""
}

func profitGrowth(s Story, in Input) (string, string) {
	for _, years := range yearResults(s, in) {
		if len(years) < 2 {
			continue
		}
		now, before := years[0], years[1]
		return verdictOf(now.profit > before.profit && now.profit > 0, profitFinding(now, before))
	}
	return NeedsHistory, ""
}

// profitFinding words a year's profit that is not above the one before it, or not above zero.
func profitFinding(now, before yearResult) string {
	cur, prev := now.profit, before.profit
	digits := places(cur/1e7, prev/1e7)
	amount := func(rs float64) string { return fmt.Sprintf("Rs %.*f crore", digits, math.Abs(rs)/1e7) }
	word := "profit"
	if cur < 0 {
		word = "loss"
	}
	switch {
	case cur == prev:
		return fmt.Sprintf("Net %s in %s was %s, the same as in %s.", word, now.span, amount(cur), before.span)
	case cur == 0 && prev < 0:
		return fmt.Sprintf(
			"Net profit in %s was zero, after a net loss of %s in %s.",
			now.span,
			amount(prev),
			before.span,
		)
	case cur >= 0:
		return fmt.Sprintf(
			"Net profit fell to %s in %s from %s in %s.",
			amount(cur),
			now.span,
			amount(prev),
			before.span,
		)
	case prev >= 0:
		return fmt.Sprintf(
			"Net profit of %s in %s turned to a net loss of %s in %s.",
			amount(prev),
			before.span,
			amount(cur),
			now.span,
		)
	case cur > prev:
		return fmt.Sprintf(
			"Net loss narrowed to %s in %s from %s in %s, and is still a loss.",
			amount(cur), now.span, amount(prev), before.span,
		)
	default:
		return fmt.Sprintf(
			"Net loss widened to %s in %s from %s in %s.",
			amount(cur),
			now.span,
			amount(prev),
			before.span,
		)
	}
}

// growthYears is how far back the EPS and book value growth checks look.
const growthYears = 3

func epsGrowth(s Story, in Input) (string, string) {
	return perShareGrowth(s, in, "EPS", func(r FiscalYear) *float64 { return r.EPS }, true)
}

func bookValueGrowth(s Story, in Input) (string, string) {
	return perShareGrowth(s, in, "Book value per share", func(r FiscalYear) *float64 { return r.BookValue }, false)
}

// perShareGrowth compares a per-share figure with the one three fiscal years earlier. A
// bonus splits the same company into more shares, so the new figure is multiplied back up.
// It may rest on the year before the last one filed: many companies file no Q4 on time.
func perShareGrowth(
	s Story, in Input, what string, get func(FiscalYear) *float64, aboveZero bool,
) (string, string) {
	values, newest := yearly(s.FiscalYears, get)
	before, ok := values[newest-growthYears]
	if !ok || newest < filedYear(in.today())-1 {
		return NeedsHistory, ""
	}
	filed, factor := values[newest], 1.0
	for _, r := range s.FiscalYears {
		// A year's bonus goes ex in the year after, so the newest year's own is not in its shares yet.
		if r.Year >= newest-growthYears && r.Year < newest {
			factor *= 1 + deref(r.Bonus)/100
		}
	}
	now := filed * factor
	digits := places(now, before)
	verb, tail := "fell to", ""
	if now > before {
		verb, tail = "rose to", ", and is still not above zero"
	}
	finding := fmt.Sprintf(
		"%s %s Rs %.*f in %s from Rs %.*f in %s",
		what, verb, digits, now, fiscalYear(newest), digits, before, fiscalYear(newest-growthYears),
	)
	if now == before {
		finding = fmt.Sprintf(
			"%s was Rs %.*f in %s, the same as in %s",
			what, digits, now, fiscalYear(newest), fiscalYear(newest-growthYears),
		)
	}
	if factor > 1 {
		tail += fmt.Sprintf(", counting the bonus shares since (Rs %.2f as filed)", filed)
	}
	return verdictOf(now > before && (now > 0 || !aboveZero), finding+tail+".")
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

// returnOnEquity takes trailing EPS over the latest book value, else both from the last full
// fiscal year. An annualized quarter would let a hydro company's monsoon stand for its year.
func returnOnEquity(s Story, in Input) (string, string) {
	quarters, _ := parse(in.Fundamentals)
	if e, ok := LatestEarnings(in.Fundamentals); ok && e.Trailing {
		// A book value of exactly zero is a blank in the feed; a negative one is real.
		latest := quarters[len(quarters)-1]
		if book := latest.row.BookValue; book.Valid && book.Float64 != 0 {
			return equityReturn(e.EPS, book.Float64, earningsBasis(e), latest.String())
		}
	}
	for _, r := range s.FiscalYears {
		if r.Year < filedYear(in.today()) {
			break
		}
		if r.EPS != nil && deref(r.BookValue) != 0 {
			return equityReturn(*r.EPS, *r.BookValue, fiscalYear(r.Year), fiscalYear(r.Year))
		}
	}
	return NeedsHistory, ""
}

func equityReturn(eps, book float64, basis, bookPeriod string) (string, string) {
	if book < 0 {
		return Watch, fmt.Sprintf(
			"Book value per share is below zero, at Rs %.2f (%s), so there is no equity to earn a return on.",
			book,
			bookPeriod,
		)
	}
	roe := eps * 100 / book
	return verdictOf(roe >= roeFloor, fmt.Sprintf(
		"Return on equity is %.*f%% (%s), below the %d%% line.", places(roe, roeFloor), roe, basis, roeFloor,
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

// dividendRecord never reads a "not recorded" year as no dividend, and leaves out a newest
// year whose general meeting has not decided yet. One year known to be without is enough for
// a Watch, whatever the unrecorded ones turn out to be.
func dividendRecord(s Story, _ Input) (string, string) {
	if len(s.FiscalYears) == 0 {
		return NeedsHistory, ""
	}
	rows := map[fiscal.Year]FiscalYear{}
	for _, r := range s.FiscalYears {
		rows[r.Year] = r
	}
	newest := s.FiscalYears[0].Year
	if rows[newest].Payout == "not recorded" {
		newest--
	}
	unrecorded := false
	var without []string
	for y := newest - 2; y <= newest; y++ {
		r, ok := rows[y]
		if !ok || r.Payout == "not recorded" {
			unrecorded = true
			continue
		}
		if deref(r.Cash) <= 0 && deref(r.Bonus) <= 0 {
			without = append(without, fiscalYear(y))
		}
	}
	if len(without) == 0 && unrecorded {
		return NeedsHistory, ""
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

// microInsurers have a lower legal minimum than the class the exchange lists them in.
var microInsurers = []string{"CREST", "GMLI", "NMIC"}

// paidUpFloor is an insurer's legal minimum paid-up capital in rupees; 0 for anyone else.
func paidUpFloor(c sqlc.Company) float64 {
	switch {
	case c.Sector != "Life Insurance" && c.Sector != "Non Life Insurance":
		return 0
	case slices.Contains(microInsurers, c.Symbol):
		return 75e7
	case c.Sector == "Life Insurance":
		return 500e7
	default:
		return 250e7
	}
}

func paidUpCapital(_ Story, in Input) (string, string) {
	quarters, _ := parse(in.Fundamentals)
	if len(quarters) == 0 || quarters[len(quarters)-1].row.PaidUpCapital.Float64 <= 0 {
		return NeedsHistory, ""
	}
	latest, floor := quarters[len(quarters)-1], paidUpFloor(in.Company)
	paid := latest.row.PaidUpCapital.Float64
	digits := places(paid/1e7, floor/1e7)
	return verdictOf(paid >= floor, fmt.Sprintf(
		"Paid-up capital is Rs %.*f crore (%s), below the legal minimum of Rs %.*f crore.",
		digits, paid/1e7, latest, digits, floor/1e7,
	))
}

func faceValue(_ Story, in Input) (string, string) {
	quarters, _ := parse(in.Fundamentals)
	if len(quarters) == 0 || quarters[len(quarters)-1].row.BookValue.Float64 == 0 {
		return NeedsHistory, ""
	}
	latest := quarters[len(quarters)-1]
	book := latest.row.BookValue.Float64
	return verdictOf(book >= parValue, fmt.Sprintf(
		"Book value per share is Rs %.*f (%s), below the face value of Rs %d.",
		places(book, parValue), book, latest, parValue,
	))
}
