package story

import (
	"slices"
	"testing"

	"github.com/voidarchive/ntx/internal/database/sqlc"
)

// Closes and previous closes are the stored ones.
func TestExDates(t *testing.T) {
	session := func(date string, previous float64) sqlc.Price {
		return sqlc.Price{BusinessDate: date, PreviousClose: num(previous), ClosePrice: num(previous)}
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
		// Both look like an ex-day, but no recorded bonus gives the ratio.
		{"PRIN, 0.751", []sqlc.Price{session("2026-12-22", 430.92), price("2026-12-21", 574)}, prin, nil},
		{"GVL, 0.833 with no notice", []sqlc.Price{session("2026-12-15", 450), price("2026-12-14", 540)}, nil, nil},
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
		if got := exDates(tc.prices, tc.actions); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
