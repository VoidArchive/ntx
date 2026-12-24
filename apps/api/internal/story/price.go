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

// PriceView is where the price sits against the sector and the company's own past
// (GLOSSARY: Price label). It says nothing about Quality.
type PriceView struct {
	Label string // low | fair | high, "" when it cannot be given
	Text  string // the figures behind the label, or why there is none
}

// The price is low at or under the first multiple of the usual level, high at or over the second.
const (
	lowPrice  = 0.80
	highPrice = 1.25
)

// A median over fewer companies or quarters than this is not compared with.
const (
	minPeers       = 5
	minOwnQuarters = 8
)

// A last trade older than this many days says nothing about what the shares cost now.
const maxPriceAge = 30

// otherFaceValue are the companies whose shares are not Rs 100, which every PE here assumes.
var otherFaceValue = []string{"SHL", "HATHY"}

func priceView(s Story, in Input) PriceView {
	if slices.Contains(otherFaceValue, in.Company.Symbol) {
		return PriceView{
			Text: "No price label: the face value of its share is not Rs 100, so PE and PB cannot be compared.",
		}
	}
	quarters, _ := parse(in.Fundamentals)
	var multiples []float64
	var parts []string
	for _, st := range s.Strips[:2] {
		found, against := comparisons(st)
		if len(found) == 0 {
			continue
		}
		multiples = append(multiples, found...)
		basis := quarters[len(quarters)-1].String()
		if e, ok := LatestEarnings(in.Fundamentals); ok && st.Ratio == "pe" {
			basis = earningsBasis(e)
		}
		parts = append(
			parts,
			fmt.Sprintf("%s is %.2fx (%s) against %s", strings.ToUpper(st.Ratio), *st.Value, basis, against),
		)
	}
	if len(multiples) < 2 {
		return PriceView{
			Text: "No price label: fewer than two comparisons of PE and PB with the sector or its own past can be made.",
		}
	}
	traded := lastTraded(in.Prices)
	if traded == "" {
		return PriceView{Text: "No price label: no trade of its shares is on record."}
	}
	if traded < day(in.today().AddDate(0, 0, -maxPriceAge)) {
		return PriceView{Text: fmt.Sprintf(
			"No price label: its shares last traded on %s, more than %d days ago.", traded, maxPriceAge,
		)}
	}
	factor, bonuses := uncountedBonuses(in, quarters)
	m := Median(multiples).Median * factor
	label := "fair"
	switch {
	case m <= lowPrice:
		label = "low"
	case m >= highPrice:
		label = "high"
	}
	text := fmt.Sprintf(
		"At Rs %.2f on %s, %s; the median of these %s comparisons is %.*f times the usual level",
		s.Quote.Close, s.Quote.Date, strings.Join(parts, "; "), numberWords[len(multiples)],
		max(places(m, lowPrice), places(m, highPrice)), m,
	)
	if len(bonuses) > 0 {
		text += fmt.Sprintf(", counting %s, not yet in the filed share count", sentenceList(bonuses))
	}
	return PriceView{Label: label, Text: text + "."}
}

// lastTraded is the newest session with a volume, "" without one: the exchange repeats the
// old close, with no volume, on a day nobody traded.
func lastTraded(prices []sqlc.Price) string {
	for _, p := range prices {
		if p.Volume.Int64 > 0 {
			return p.BusinessDate
		}
	}
	return ""
}

// comparisons are one ratio's multiples of the medians it can be held against, with those
// medians in words. A ratio that is not above zero has none.
func comparisons(st Strip) ([]float64, string) {
	if st.Value == nil || *st.Value <= 0 {
		return nil, ""
	}
	var multiples []float64
	var against []string
	if st.Sector.Count >= minPeers && st.Sector.Median > 0 {
		multiples = append(multiples, *st.Value/st.Sector.Median)
		against = append(against, fmt.Sprintf("a sector median of %.2fx", st.Sector.Median))
	}
	if st.Own.Count >= minOwnQuarters && st.Own.Median > 0 {
		multiples = append(multiples, *st.Value/st.Own.Median)
		against = append(against, fmt.Sprintf("its own median of %.2fx over %d quarters", st.Own.Median, st.Own.Count))
	}
	return multiples, sentenceList(against)
}

// uncountedBonuses is what to multiply a PE or PB by for bonuses the price has already
// fallen for while the filed EPS and book value still rest on the old share count. The
// filing date does not tell: many file a quarter that ended after the ex-date on the old
// count. So a bonus is uncounted while paid-up capital has not moved since the fiscal year
// before the ex-date; a move of another size cannot be read, and is left alone.
func uncountedBonuses(in Input, quarters []filing) (float64, []string) {
	factor := 1.0
	var out []string
	for i := range len(in.Prices) - 1 {
		p := in.Prices[i]
		b := bonusBetween(in.Prices[i+1].ClosePrice.Float64, p.PreviousClose.Float64, p.BusinessDate, in.Actions)
		if b == 0 {
			continue
		}
		before := capitalBefore(p, quarters)
		latest := quarters[len(quarters)-1].row.PaidUpCapital.Float64
		if before <= 0 || latest <= 0 || math.Abs(latest/before-1) >= b/200 {
			continue
		}
		factor *= 1 + b/100
		out = append(out, fmt.Sprintf("the %g%% bonus that went ex on %s", b, p.BusinessDate))
	}
	return factor, out
}

// capitalBefore is the paid-up capital in the last filing for a quarter of an earlier fiscal
// year than the session's; 0 without one.
func capitalBefore(p sqlc.Price, quarters []filing) float64 {
	day, err := time.Parse(time.DateOnly, p.BusinessDate)
	if err != nil {
		return 0
	}
	year, err := fiscal.YearOf(day)
	if err != nil {
		return 0
	}
	for _, f := range slices.Backward(quarters) {
		if f.year < year {
			return f.row.PaidUpCapital.Float64
		}
	}
	return 0
}
