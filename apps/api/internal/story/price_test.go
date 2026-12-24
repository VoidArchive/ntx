package story

import (
	"database/sql"
	"testing"

	"github.com/voidarchive/ntx/internal/database/sqlc"
)

// priced is a story at Rs 200 whose PE and PB sit at these multiples of medians of 10x and 2x.
func priced(peSector, peOwn, pbSector, pbOwn float64) Story {
	return Story{
		Quote: &Quote{Close: 200, Date: "2026-12-23"},
		Strips: []Strip{
			{
				Ratio: "pe", Value: ptr(10),
				Sector: Range{Median: 10 / peSector, Count: 9}, Own: Range{Median: 10 / peOwn, Count: 12},
			},
			{
				Ratio: "pb", Value: ptr(2),
				Sector: Range{Median: 2 / pbSector, Count: 9}, Own: Range{Median: 2 / pbOwn, Count: 12},
			},
		},
	}
}

func traded(date string) sqlc.Price {
	p := price(date, 200)
	p.PreviousClose, p.Volume = num(200), sql.NullInt64{Int64: 10, Valid: true}
	return p
}

func TestPriceView(t *testing.T) {
	const few = "No price label: fewer than two comparisons of PE and PB with the sector or its own past can be made."
	in := nineQuarters(1e7, 1e7, 100)
	in.Prices = []sqlc.Price{traded("2026-12-23")}
	bank, shl := in, in
	bank.Company = nabil
	shl.Company.Symbol = "SHL"
	loss := priced(1, 1, 0.5, 0.5)
	loss.Strips[0].Value = nil
	negative := priced(1, 1, 1, 1)
	negative.Strips[0].Value, negative.Strips[1].Value = nil, ptr(-3)
	thin := priced(1, 1, 1, 1)
	thin.Strips[0].Sector.Count, thin.Strips[0].Own.Count = 4, 7
	thin.Strips[1].Own.Count = 7
	// The close of the 23rd repeats the one of the last trade.
	idleSince := func(date string) Input {
		idle := bank
		idle.Prices = []sqlc.Price{price("2026-12-23", 200), traded(date)}
		return idle
	}
	untraded := bank
	untraded.Prices = []sqlc.Price{price("2026-12-23", 200)}
	for _, tc := range []struct {
		name string
		s    Story
		in   Input
		want PriceView
	}{
		{"low on the line", priced(0.8, 0.8, 0.8, 0.8), bank, PriceView{
			"low",
			"At Rs 200.00 on 2026-12-23, PE is 10.00x (four quarters to Q1 2083/84) against a sector median of 12.50x " +
				"and its own median of 12.50x over 12 quarters; PB is 2.00x (Q1 2083/84) against a sector median of 2.50x " +
				"and its own median of 2.50x over 12 quarters; the median of these four comparisons is 0.80 times the usual level.",
		}},
		{"just above it", priced(0.801, 0.801, 0.801, 0.801), bank, PriceView{
			"fair",
			"At Rs 200.00 on 2026-12-23, PE is 10.00x (four quarters to Q1 2083/84) against a sector median of 12.48x " +
				"and its own median of 12.48x over 12 quarters; PB is 2.00x (Q1 2083/84) against a sector median of 2.50x " +
				"and its own median of 2.50x over 12 quarters; the median of these four comparisons is 0.801 times the usual level.",
		}},
		{"high on the line, from PB alone after a loss", func() Story {
			s := priced(1, 1, 1.25, 1.25)
			s.Strips[0].Value = nil
			return s
		}(), bank, PriceView{
			"high",
			"At Rs 200.00 on 2026-12-23, PB is 2.00x (Q1 2083/84) against a sector median of 1.60x " +
				"and its own median of 1.60x over 12 quarters; the median of these two comparisons is 1.25 times the usual level.",
		}},
		{"negative ratios", negative, bank, PriceView{Text: few}},
		{"medians over too few", thin, bank, PriceView{Text: few}},
		{"another face value", priced(1, 1, 1, 1), shl, PriceView{
			Text: "No price label: the face value of its share is not Rs 100, so PE and PB cannot be compared.",
		}},
		{"last traded 31 days ago", priced(0.8, 0.8, 0.8, 0.8), idleSince("2026-11-23"), PriceView{
			Text: "No price label: its shares last traded on 2026-11-23, more than 30 days ago.",
		}},
		{"never traded", priced(0.8, 0.8, 0.8, 0.8), untraded, PriceView{
			Text: "No price label: no trade of its shares is on record.",
		}},
	} {
		if got := priceView(tc.s, tc.in); got != tc.want {
			t.Errorf("%s:\n got %+v\nwant %+v", tc.name, got, tc.want)
		}
	}
	if got := priceView(priced(0.8, 0.8, 0.8, 0.8), idleSince("2026-11-24")).Label; got != "low" {
		t.Errorf("last traded 30 days ago = %q", got)
	}
	if got := priceView(loss, bank).Label; got != "low" {
		t.Errorf("a loss-maker's two PB comparisons at half = %q", got)
	}
}

// A 10% bonus lifts 0.75 to 0.825 while the filed paid-up capital has not moved.
func TestPriceCountsAnUnfiledBonus(t *testing.T) {
	const paid = 1e9
	filings := func(q4, q1 float64) Input {
		return Input{
			Company: nabil,
			Fundamentals: fundamentals(1, []fixtureRow{
				{"2025-2026", "Fourth Quarter", 40, 10, 100, q4, 4e7},
				{"2026-2027", "First Quarter", 50, 10, 100, q1, 1e7},
			}),
			Prices: []sqlc.Price{
				traded("2026-12-23"),
				{BusinessDate: "2026-09-30", PreviousClose: num(200), ClosePrice: num(200)},
				price("2026-09-29", 220),
			},
			Actions: []sqlc.CorporateAction{notice("2025-2026", 10, 0, 0, "")},
			Today:   "2026-12-24",
		}
	}
	for _, tc := range []struct {
		name   string
		q4, q1 float64
		want   string
	}{
		{"not filed yet, though the quarter ended after the ex-date", paid, paid, "fair"},
		{"filed", paid, paid * 1.1, "low"},
		{"moved by something else", paid, paid * 0.9, "low"},
	} {
		if got := priceView(priced(0.75, 0.75, 0.75, 0.75), filings(tc.q4, tc.q1)); got.Label != tc.want {
			t.Errorf("%s: got %+v, want %q", tc.name, got, tc.want)
		}
	}
	const want = "At Rs 200.00 on 2026-12-23, PE is 10.00x (annualized EPS, Q1 2083/84) against a sector median of 13.33x " +
		"and its own median of 13.33x over 12 quarters; PB is 2.00x (Q1 2083/84) against a sector median of 2.67x " +
		"and its own median of 2.67x over 12 quarters; the median of these four comparisons is 0.83 times the usual level, " +
		"counting the 10% bonus that went ex on 2026-09-30, not yet in the filed share count."
	if got := priceView(priced(0.75, 0.75, 0.75, 0.75), filings(paid, paid)).Text; got != want {
		t.Errorf("\n got %q\nwant %q", got, want)
	}
}
