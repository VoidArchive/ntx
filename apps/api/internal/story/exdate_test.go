package story

import (
	"slices"
	"testing"

	"github.com/voidarchive/ntx/internal/database/sqlc"
)

// Closes and previous closes are the stored ones.
func TestPriceCuts(t *testing.T) {
	session := func(date string, previous float64) sqlc.Price {
		return sqlc.Price{BusinessDate: date, PreviousClose: num(previous), ClosePrice: num(previous)}
	}
	row := func(date string, open, low, closed, previous float64) sqlc.Price {
		return sqlc.Price{
			BusinessDate:  date,
			OpenPrice:     num(open),
			LowPrice:      num(low),
			ClosePrice:    num(closed),
			PreviousClose: num(previous),
		}
	}
	ddbl := []sqlc.CorporateAction{notice("2025-2026", 10, 5, 0, ""), notice("2024-2025", 10, 5, 0, "")}
	prin := []sqlc.CorporateAction{notice("2024-2025", 8.7, 0.4679, 0, ""), notice("2023-2024", 18, 0.9474, 0, "")}
	for _, tc := range []struct {
		name    string
		prices  []sqlc.Price // newest first
		actions []sqlc.CorporateAction
		want    []EventMark
	}{
		{
			"DDBL, 847.70 over 1.10",
			[]sqlc.Price{session("2026-12-22", 770.64), price("2026-12-21", 847.7)},
			ddbl,
			[]EventMark{{Date: "2026-12-22", Kind: "ex", Label: "ex 10% bonus"}},
		},
		{
			"PRIN, 748 over 1.087",
			[]sqlc.Price{session("2026-04-09", 688.13), price("2026-04-08", 748)},
			prin,
			[]EventMark{{Date: "2026-04-09", Kind: "ex", Label: "ex 8.7% bonus"}},
		},
		// No recorded bonus gives these ratios, so nothing is guessed.
		{
			"PRIN, 0.751",
			[]sqlc.Price{row("2026-12-22", 435, 418.1, 422.1, 430.92), row("2026-12-21", 578, 567.8, 574, 568)},
			prin,
			[]EventMark{{
				Date: "2026-12-22", Kind: "reset", Label: "price reset",
				Note: "NEPSE lowered the starting price on 2026-12-22 from Rs 574.00 to Rs 430.92, reason not recorded in NTX.",
			}},
		},
		{
			"GVL, 0.833 with no notice",
			[]sqlc.Price{row("2026-12-15", 460, 442, 444, 450), row("2026-12-14", 550, 539.5, 540, 544.9)},
			nil,
			[]EventMark{{
				Date: "2026-12-15", Kind: "reset", Label: "price reset",
				Note: "NEPSE lowered the starting price on 2026-12-15 from Rs 540.00 to Rs 450.00, reason not recorded in NTX.",
			}},
		},
		// A fall of 15% from an unchanged reference.
		{
			"RHPL, two real falls",
			[]sqlc.Price{
				row("2026-08-31", 183, 163.9, 165.9, 188), row("2026-08-30", 195, 175, 188, 205.2),
				row("2026-08-26", 230, 205.2, 205.2, 241.4), row("2026-08-25", 243, 240.7, 241.4, 243),
			},
			nil, nil,
		},
		// The reference is a price the session before traded at: 388 between 385.10 and 416.10.
		{
			"SINDU, another reading of the close",
			[]sqlc.Price{row("2026-12-11", 381, 381, 394.9, 388), row("2026-12-10", 395, 385.1, 416.1, 405)},
			nil, nil,
		},
		// SAPIL's row repeats the session before, so it closed on the prior close and not near the reference.
		{
			"SAPIL, a stale row",
			[]sqlc.Price{row("2026-08-30", 1273.5, 1273.5, 1394.8, 1212.9), row("2026-08-27", 1273.5, 1273.5, 1394.8, 1212.9)},
			nil, nil,
		},
		// A stale previous close, which happens to be the close less the cash dividend.
		{"DDBL, noise", []sqlc.Price{session("2026-09-27", 856), price("2026-09-24", 861)}, ddbl, nil},
		{"near a match", []sqlc.Price{session("2026-12-22", 771), price("2026-12-21", 847.7)}, ddbl, nil},
		{"no previous close", []sqlc.Price{price("2026-12-22", 761.2), price("2026-12-21", 847.7)}, ddbl, nil},
		{
			"a bonus of the running year",
			[]sqlc.Price{session("2026-12-22", 770.64), price("2026-12-21", 847.7)},
			[]sqlc.CorporateAction{notice("2026-2027", 10, 0, 0, "")},
			nil,
		},
		{"one price", []sqlc.Price{price("2026-12-22", 761.2)}, ddbl, nil},
		{"no prices", nil, ddbl, nil},
	} {
		if got := priceCuts(tc.prices, tc.actions); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
