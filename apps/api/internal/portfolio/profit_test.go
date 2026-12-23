package portfolio

import (
	"math"
	"testing"

	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
	"github.com/voidarchive/ntx/internal/database/sqlc"
)

func TestProfitIsValueLessTheCostOfTheSharesHeld(t *testing.T) {
	const missing = -1
	for name, tt := range map[string]struct {
		txs         []sqlc.Transaction
		close       float64
		fund        bool
		rs, percent float64
		note        string
	}{
		"gain": {[]sqlc.Transaction{tx("buy", "2026-01-01", 10, 100)}, 130, false, 300, 30, ""},
		"loss": {[]sqlc.Transaction{tx("buy", "2026-01-01", 10, 100)}, 75, false, -250, -25, ""},
		// 100 at 110 become 110 at 100: a close that falls to 100 after the bonus is no loss.
		"bonus shares": {
			[]sqlc.Transaction{tx("buy", "2026-01-01", 100, 110), tx("bonus", "2026-02-01", 10, 0)}, 100, false, 0, 0, "",
		},
		// The 4 sold leave at cost, so only the 6 held count, whatever the sale brought in.
		"partial sale": {
			[]sqlc.Transaction{tx("buy", "2026-01-01", 10, 100), tx("sell", "2026-02-01", 4, 900)}, 110, false, 60, 10, "",
		},
		"fund at its NAV":  {[]sqlc.Transaction{tx("buy", "2026-01-01", 1000, 10)}, 10.5, true, 500, 5, ""},
		"no close":         {[]sqlc.Transaction{tx("buy", "2026-01-01", 10, 100)}, missing, false, 0, 0, "no close recorded"},
		"no NAV":           {[]sqlc.Transaction{tx("buy", "2026-01-01", 10, 10)}, missing, true, 0, 0, "no NAV recorded"},
		"zero cost":        {[]sqlc.Transaction{tx("bonus", "2026-01-01", 10, 0)}, 100, false, 0, 0, "no cost recorded"},
		"watched, no note": {nil, 100, false, 0, 0, ""},
	} {
		h := &ntxv1.Holding{IsFund: tt.fund}
		h.Quantity, h.Wac = position(tt.txs)
		if tt.close != missing {
			h.Close, h.Value = &tt.close, float64(h.Quantity)*tt.close
		}
		profit(h)
		if set := tt.note == "" && tt.txs != nil; (h.ProfitRs != nil) != set || (h.ProfitPercent != nil) != set {
			t.Errorf("%s: profit set %v, want %v", name, h.ProfitRs != nil, set)
		}
		if math.Abs(h.GetProfitRs()-tt.rs) > 1e-6 || math.Abs(h.GetProfitPercent()-tt.percent) > 1e-6 ||
			h.GetProfitNote() != tt.note {
			t.Errorf("%s: Rs %v, %v%%, %q", name, h.GetProfitRs(), h.GetProfitPercent(), h.GetProfitNote())
		}
	}
}

func TestProfitTotalCountsOnlyWhatHasAPriceAndACost(t *testing.T) {
	held := func(wac, close float64) *ntxv1.Holding {
		h := &ntxv1.Holding{Quantity: 10, Wac: wac, Close: &close, Value: 10 * close}
		profit(h)
		return h
	}
	unpriced := &ntxv1.Holding{Quantity: 10, Wac: 5000}
	watched := &ntxv1.Holding{}
	for want, holdings := range map[string][]*ntxv1.Holding{
		"Your holdings are worth Rs 1,000 more than they cost, +50.0%.": {held(100, 250), held(100, 50), watched},
		"Your holdings are worth Rs 500 less than they cost, -50.0%. " +
			"1 holding is left out because it has no price or no cost recorded.": {held(100, 50), unpriced},
		"Your holdings are worth what they cost. " +
			"2 holdings are left out because they have no price or no cost recorded.": {held(100, 100), unpriced, held(0, 90)},
		"": {unpriced, watched},
	} {
		p := &ntxv1.GetPortfolioResponse{Holdings: holdings}
		profitTotal(p)
		if p.GetProfitOpening() != want || (p.ProfitRs != nil) != (want != "") {
			t.Errorf("got %q, want %q", p.GetProfitOpening(), want)
		}
	}
}
