package story

import (
	"fmt"
	"math"
	"time"

	"github.com/voidarchive/ntx/internal/database/sqlc"
	"github.com/voidarchive/ntx/internal/fiscal"
)

// exTolerance is how far, in rupees, a stored previous close may be from the bonus
// arithmetic: the exchange divides by 1 plus the bonus and rounds to the paisa.
const exTolerance = 0.02

// exYears is how many ended fiscal years back a bonus may still be going ex.
const exYears = 2

// exDates marks the sessions that opened on a price cut for a bonus issue: the exchange's
// previous close is then the prior stored close over 1 plus the bonus. The feed dates no
// ex-day, and previous closes are often stale, so only an exact match with a recorded bonus
// counts. Cash is left out: the exchange does not take it off. Prices come newest first.
func exDates(prices []sqlc.Price, actions []sqlc.CorporateAction) []EventMark {
	var out []EventMark
	for i := range len(prices) - 1 {
		p, before := prices[i], prices[i+1]
		if !p.PreviousClose.Valid || !before.ClosePrice.Valid {
			continue
		}
		if b := bonusBetween(before.ClosePrice.Float64, p.PreviousClose.Float64, p.BusinessDate, actions); b > 0 {
			out = append(out, EventMark{Date: p.BusinessDate, Kind: "ex", Label: fmt.Sprintf("ex %g%% bonus", b)})
		}
	}
	return out
}

// bonusBetween is the recorded bonus, in %, that turns one close into the next day's
// previous close; 0 when none does.
func bonusBetween(closed, previous float64, date string, actions []sqlc.CorporateAction) float64 {
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return 0
	}
	current, err := fiscal.YearOf(day)
	if err != nil {
		return 0
	}
	for _, a := range actions {
		bonus := a.BonusPercentage.Float64
		year, err := fiscal.ParseYear(a.FiscalYear)
		if err != nil || bonus <= 0 || year >= current || year < current-exYears {
			continue
		}
		// A bonus too small to move the price past the tolerance would match any quiet day.
		cut := closed / (1 + bonus/100)
		if closed-cut > 2*exTolerance && math.Abs(previous-cut) <= exTolerance {
			return bonus
		}
	}
	return 0
}
