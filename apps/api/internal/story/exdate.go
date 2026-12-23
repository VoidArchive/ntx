package story

import (
	"database/sql"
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

// resetCut is the smallest cut in the reference price, as a share of the prior close, marked
// without a bonus behind it. Smaller gaps are mostly stale rows.
const resetCut = 0.04

// priceCuts marks the sessions NEPSE opened on a lowered price, newest first like the prices.
// The feed dates no ex-day and its previous closes are often stale, so a cut is a bonus only on
// an exact match with a recorded one, and otherwise a reset nothing here explains. Cash is left
// out: the exchange does not take it off.
func priceCuts(prices []sqlc.Price, actions []sqlc.CorporateAction) []EventMark {
	var out []EventMark
	for i := range len(prices) - 1 {
		p, before := prices[i], prices[i+1]
		if !p.PreviousClose.Valid || !before.ClosePrice.Valid {
			continue
		}
		closed, previous := before.ClosePrice.Float64, p.PreviousClose.Float64
		if b := bonusBetween(closed, previous, p.BusinessDate, actions); b > 0 {
			out = append(out, EventMark{Date: p.BusinessDate, Kind: "ex", Label: fmt.Sprintf("ex %g%% bonus", b)})
			continue
		}
		if isReset(p, before) {
			out = append(out, EventMark{
				Date: p.BusinessDate, Kind: "reset", Label: "price reset",
				Note: fmt.Sprintf(
					"NEPSE lowered the starting price on %s from Rs %.2f to Rs %.2f, reason not recorded in NTX.",
					p.BusinessDate, closed, previous,
				),
			})
		}
	}
	return out
}

// isReset tells a lowered reference price from a stale one: the session traded around it, and
// the session before never did. A price inside that session's range is another reading of its
// close, as after a jump in the last trades (SINDU 2026-12-11).
func isReset(p, before sqlc.Price) bool {
	closed, previous := before.ClosePrice.Float64, p.PreviousClose.Float64
	near := func(v sql.NullFloat64) bool {
		return v.Valid && math.Abs(v.Float64-previous) < math.Abs(v.Float64-closed)
	}
	return previous > 0 && previous < closed*(1-resetCut) &&
		before.LowPrice.Valid && previous < before.LowPrice.Float64 &&
		near(p.OpenPrice) && near(p.ClosePrice)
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
