package hydro

import (
	"fmt"
	"strconv"
	"strings"

	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
)

// statePhrases are the states in prose, worst first, each before the basins it holds in.
var statePhrases = []struct {
	state ntxv1.PlantState
	text  string
}{
	{ntxv1.PlantState_PLANT_STATE_HIGH_DISCHARGE, "high discharge in"},
	{ntxv1.PlantState_PLANT_STATE_HEAVY_RAIN, "heavy rain in"},
	{ntxv1.PlantState_PLANT_STATE_UNSPECIFIED, "state unknown in"},
}

// MapOpening opens the /hydro page: counts, then the basins with plants grouped by their
// state on the newest reading day, the normal ones last.
func MapOpening(plants []*ntxv1.Plant, basins []*ntxv1.Basin) string {
	companies, rivers := map[string]bool{}, map[string]bool{}
	day := ""
	for _, p := range plants {
		companies[p.Symbol] = true
		rivers[p.River] = true
		day = max(day, p.Latest.GetDay())
	}
	s := fmt.Sprintf("%d plants of %d listed companies on %d rivers.", len(plants), len(companies), len(rivers))
	if day == "" {
		return s + " No readings yet."
	}
	byState := map[ntxv1.PlantState][]string{}
	for _, b := range basins {
		if b.PlantCount > 0 {
			byState[b.State] = append(byState[b.State], b.Name)
		}
	}
	normal := byState[ntxv1.PlantState_PLANT_STATE_NORMAL]
	var parts []string
	for _, p := range statePhrases {
		if names := byState[p.state]; len(names) > 0 {
			parts = append(parts, p.text+" "+theBasins(names)+".")
		}
	}
	switch {
	case len(parts) == 0 && len(normal) > 1:
		return fmt.Sprintf("%s All %d basins are normal on %s.", s, len(normal), day)
	case len(normal) > 1:
		parts = append(parts, fmt.Sprintf("the other %d are normal.", len(normal)))
	case len(normal) == 1:
		parts = append(parts, theBasins(normal)+" is normal.")
	}
	for i := 1; i < len(parts); i++ {
		parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
	}
	return s + " On " + day + ": " + strings.Join(parts, " ")
}

// theBasins names basins in prose: "the Koshi, Gandaki and Karnali basins".
func theBasins(names []string) string {
	if len(names) == 1 {
		return "the " + names[0] + " basin"
	}
	return "the " + list(names) + " basins"
}

// list joins names as prose: "A", "A and B", "A, B and C".
func list(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// CompanyOpening heads the company page's Plants section:
// "Two plants, 36 MW, on the Trishuli (Gandaki)."
func CompanyOpening(plants []*ntxv1.Plant) string {
	if len(plants) == 0 {
		return ""
	}
	mw := 0.0
	var rivers []string
	basins := map[string]bool{}
	seen := map[string]bool{}
	for _, p := range plants {
		mw += p.Mw
		basins[p.Basin] = true
		if !seen[p.River] {
			seen[p.River] = true
			rivers = append(rivers, p.River)
		}
	}
	// One basin is named once at the end; several are named beside each river.
	names := make([]string, len(rivers))
	for i, r := range rivers {
		names[i] = "the " + r
		if len(basins) > 1 {
			names[i] += " (" + basinOf(plants, r) + ")"
		}
	}
	where := list(names)
	if len(basins) == 1 {
		where += " (" + plants[0].Basin + ")"
	}
	return fmt.Sprintf(
		"%s, %s MW, on %s.",
		countWord(len(plants), "plant"),
		strconv.FormatFloat(mw, 'f', -1, 64),
		where,
	)
}

// Threshold names the figure the High discharge rule compares this plant against.
func Threshold(p95 float64) string {
	return fmt.Sprintf("High discharge for this plant is above %s m³/s modelled, its ten-year 95th percentile.",
		strconv.FormatFloat(p95, 'f', 1, 64))
}

// GridMissNote stands where a discharge figure would, for a plant GridMisses turns down.
const GridMissNote = "not usable: the model grid misses this river"

// GridMissReason stands in Threshold's place and shows the test that failed.
func GridMissReason(p95, mw float64) string {
	return fmt.Sprintf("Modelled discharge here is %s. Its ten-year 95th percentile, %s m³/s, "+
		"could not make %s MW even with a 1,000 m drop.",
		GridMissNote, strconv.FormatFloat(p95, 'f', 1, 64), strconv.FormatFloat(mw, 'f', -1, 64))
}

func basinOf(plants []*ntxv1.Plant, river string) string {
	for _, p := range plants {
		if p.River == river {
			return p.Basin
		}
	}
	return ""
}

var smallNumbers = []string{"", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine"}

func countWord(n int, noun string) string {
	word := strconv.Itoa(n)
	if n < len(smallNumbers) {
		word = smallNumbers[n]
	}
	if n == 1 {
		return word + " " + noun
	}
	return word + " " + noun + "s"
}
