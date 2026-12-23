package hydro

import (
	"fmt"
	"time"

	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
	"github.com/voidarchive/ntx/internal/database/sqlc"
)

// HeavyRainMM is the Department of Hydrology and Meteorology's 24-hour "heavy" category.
const HeavyRainMM = 50.0

// StaleAfter is how old the latest reading may be before the page labels it stale.
const StaleAfter = 2 * 24 * time.Hour

// Rules are printed on the page beside the states they produce, as the checks are.
var Rules = []*ntxv1.Rule{
	{
		Name: "Heavy rain",
		Text: fmt.Sprintf("The day's rain at the plant is %.0f mm or more, the Department of Hydrology and "+
			"Meteorology's 24-hour \"heavy\" category (DHM forecast terminology).", HeavyRainMM),
	},
	{
		Name: "High discharge",
		Text: "The day's modelled discharge at the plant is above the 95th percentile of the plant's own " +
			"stored daily discharge over the last ten years. Discharge is modelled by GloFAS on a 5 km grid. " +
			"Nobody measured it at the river. Readings go up to today. We do not show forecasts for later days.",
	},
	{
		Name: "Discharge not usable",
		Text: "Some rivers are too narrow for the 5 km grid. We test each plant: 9.81 × its 95th percentile " +
			"of discharge in m³/s × a 1,000 m drop ÷ 1,000 has to reach its rated MW. If it does not, the grid misses " +
			"the river. The plant's rain still counts. Its discharge does not, for the plant or for its basin.",
	},
	{
		Name: "Unknown",
		Text: "The day's rain or discharge is missing and the other is not over its line, " +
			"so we cannot call the day normal.",
	},
	{
		Name: "Stale",
		Text: fmt.Sprintf("A plant's state comes from its latest reading. It is labelled stale when that reading "+
			"is more than %.0f days old.", StaleAfter.Hours()/24),
	},
	{
		Name: "Basin state",
		Text: "A basin takes the worst known state among its plants. High discharge is worse than heavy rain.",
	},
}

// maxHeadM is a drop no plant in the table exceeds, so GridMisses only turns down a
// discharge that no design could explain.
const maxHeadM = 1000.0

// GridMisses reports whether a plant's high line of modelled discharge could not produce
// its rated MW even over maxHeadM: P = 9.81 kN/m³ x flow x head, without losses. The 5 km
// cell then holds a tributary, not the plant's river.
func GridMisses(p95, mw float64) bool { return 9.81*p95*maxHeadM/1000 < mw }

// PlantState applies the two rules to the latest reading. High discharge is the
// worse state and wins when both hold; a plant without a percentile yet cannot be
// high discharge. Normal needs both figures: either call can fail on its own, and
// a missing figure is not a low one.
func PlantState(r sqlc.HydroReading, p95 float64, hasP95 bool) ntxv1.PlantState {
	if hasP95 && r.DischargeM3s.Valid && r.DischargeM3s.Float64 > p95 {
		return ntxv1.PlantState_PLANT_STATE_HIGH_DISCHARGE
	}
	if r.RainMm.Valid && r.RainMm.Float64 >= HeavyRainMM {
		return ntxv1.PlantState_PLANT_STATE_HEAVY_RAIN
	}
	if !r.RainMm.Valid || !r.DischargeM3s.Valid {
		return ntxv1.PlantState_PLANT_STATE_UNSPECIFIED
	}
	return ntxv1.PlantState_PLANT_STATE_NORMAL
}

// Stale reports whether a reading day (YYYY-MM-DD) is more than two days before today.
func Stale(day string, today time.Time) bool {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return true
	}
	midnight := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	return midnight.Sub(d) > StaleAfter
}

// BasinState is the worst state among a basin's plants; the enum orders states by severity.
func BasinState(states []ntxv1.PlantState) ntxv1.PlantState {
	worst := ntxv1.PlantState_PLANT_STATE_UNSPECIFIED
	for _, s := range states {
		worst = max(worst, s)
	}
	return worst
}
