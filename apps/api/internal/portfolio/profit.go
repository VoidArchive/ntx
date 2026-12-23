package portfolio

import (
	"fmt"
	"math"

	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
)

// profit sets a holding's paper profit: the shares still held at the latest close, or a
// fund's NAV, less what position says they cost. A zero-price bonus is already in that
// cost. Without a price or a cost it stays unset and the note says which is missing.
func profit(h *ntxv1.Holding) {
	if h.GetQuantity() == 0 {
		return
	}
	if h.GetClose() <= 0 {
		h.ProfitNote = "no close recorded"
		if h.GetIsFund() {
			h.ProfitNote = "no NAV recorded"
		}
		return
	}
	cost := float64(h.GetQuantity()) * h.GetWac()
	if cost <= 0 {
		h.ProfitNote = "no cost recorded"
		return
	}
	rs := h.GetValue() - cost
	percent := 100 * rs / cost
	h.ProfitRs, h.ProfitPercent = &rs, &percent
}

// profitTotal adds up the holdings that have a profit and says how many it leaves out.
func profitTotal(p *ntxv1.GetPortfolioResponse) {
	var rs, cost float64
	counted, left := 0, 0
	for _, h := range p.GetHoldings() {
		if h.ProfitRs != nil {
			rs += h.GetProfitRs()
			cost += float64(h.GetQuantity()) * h.GetWac()
			counted++
		} else if h.GetQuantity() > 0 {
			left++
		}
	}
	if counted == 0 {
		return
	}
	percent := 100 * rs / cost
	p.ProfitRs, p.ProfitPercent = &rs, &percent
	switch {
	case math.Round(rs) > 0:
		p.ProfitOpening = fmt.Sprintf(
			"Your holdings are worth Rs %s more than they cost, +%.1f%%.",
			rupees(rs),
			percent,
		)
	case math.Round(rs) < 0:
		p.ProfitOpening = fmt.Sprintf(
			"Your holdings are worth Rs %s less than they cost, %.1f%%.",
			rupees(-rs),
			percent,
		)
	default:
		p.ProfitOpening = "Your holdings are worth what they cost."
	}
	if left == 1 {
		p.ProfitOpening += " 1 holding is left out because it has no price or no cost recorded."
	} else if left > 1 {
		p.ProfitOpening += fmt.Sprintf(
			" %d holdings are left out because they have no price or no cost recorded.",
			left,
		)
	}
}
