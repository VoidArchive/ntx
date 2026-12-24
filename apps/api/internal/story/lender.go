package story

import (
	"fmt"
	"strings"

	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
	"github.com/voidarchive/ntx/internal/database/sqlc"
	"github.com/voidarchive/ntx/internal/fiscal"
)

// nplCeiling is the non-performing loans rule's threshold, % of total loans. NTX's own
// line, the same for every lender (ADR 0007).
const nplCeiling = 5

// capitalFloors are Nepal Rastra Bank's minimum capital ratios by class, %: Financial
// Stability Report FY 2023/24, sections 3.1.1 to 3.1.4 (ADR 0008).
var capitalFloors = map[string]int{"Commercial Banks": 11, "Development Banks": 10, "Finance": 10, "Microfinance": 8}

// nplCheck names a check that also caps the letter.
const nplCheck = "Non-performing loans"

// nplMaxLag is how many quarters NRB's figures may trail the latest filing and still count.
const nplMaxLag = 2

// IsLender is the four NEPSE classes the lender rules apply to: commercial and
// development banks, finance and microfinance (GLOSSARY: Lender).
func IsLender(sector string) bool {
	s := strings.ToLower(sector)
	return strings.Contains(s, "bank") || strings.Contains(s, "finance")
}

// ownMetric is the company's newest NRB row, nil without one. rows is one sector's, newest first.
func ownMetric(rows []sqlc.ListSectorLenderMetricsRow, companyID int64) *sqlc.ListSectorLenderMetricsRow {
	for i := range rows {
		if rows[i].CompanyID == companyID {
			return &rows[i]
		}
	}
	return nil
}

// nonPerformingLoans trusts a low figure only while it is recent: the table is updated by
// hand, and an old NPL must not keep holding up a letter. A high one stands until a newer
// figure clears it, or going stale would lift the cap on the letter.
func nonPerformingLoans(_ Story, in Input) (string, string) {
	own := ownMetric(in.LenderMetrics, in.Company.ID)
	if own == nil {
		return NeedsHistory, ""
	}
	if own.NplPercent >= nplCeiling {
		return Watch, fmt.Sprintf(
			"Non-performing loans were %.*f%% of total loans in %s %s, %s. A lender at %d%% or more is rated C at best.",
			places(
				own.NplPercent,
				nplCeiling,
			),
			own.NplPercent,
			own.Quarter,
			own.FiscalYear,
			overLine(own.NplPercent, nplCeiling),
			nplCeiling,
		)
	}
	if !recentMetric(*own, in) {
		return NeedsHistory, ""
	}
	return Holds, ""
}

// capitalRatio reads the same row under the same rule: a good figure counts only while it is
// recent, a low one stands until a newer one clears it.
func capitalRatio(_ Story, in Input) (string, string) {
	own, floor := ownMetric(in.LenderMetrics, in.Company.ID), capitalFloors[in.Company.Sector]
	if own == nil {
		return NeedsHistory, ""
	}
	if own.CarPercent < float64(floor) {
		return Watch, fmt.Sprintf(
			"The capital ratio was %.*f%% in %s %s, below Nepal Rastra Bank's minimum of %d%%.",
			places(own.CarPercent, float64(floor)), own.CarPercent, own.Quarter, own.FiscalYear, floor,
		)
	}
	if !recentMetric(*own, in) {
		return NeedsHistory, ""
	}
	return Holds, ""
}

// recentMetric says whether an NRB row is at most nplMaxLag quarters behind the latest filing.
func recentMetric(own sqlc.ListSectorLenderMetricsRow, in Input) bool {
	quarters, _ := parse(in.Fundamentals)
	if len(quarters) == 0 {
		return false
	}
	year, err := fiscal.ParseYear(own.FiscalYear)
	if err != nil {
		return false
	}
	quarter, err := fiscal.ParseQuarter(own.Quarter)
	if err != nil {
		return false
	}
	return quartersBetween(period{year, quarter}, quarters[len(quarters)-1].period) <= nplMaxLag
}

// lenderHealth is a company's newest NRB row against the listed lenders of its sector at
// that same quarter; nil without a row. The non-performing loans check reads the same row.
func lenderHealth(rows []sqlc.ListSectorLenderMetricsRow, companyID int64) *ntxv1.LenderHealth {
	own := ownMetric(rows, companyID)
	if own == nil {
		return nil
	}
	var npl, car []float64
	for _, r := range rows {
		if r.Status == "A" && r.FiscalYear == own.FiscalYear && r.Quarter == own.Quarter {
			npl = append(npl, r.NplPercent)
			car = append(car, r.CarPercent)
		}
	}
	return &ntxv1.LenderHealth{
		Period:        own.Quarter + " " + own.FiscalYear,
		PublishedDate: own.PublishedDate,
		SourceUrl:     own.SourceUrl,
		NplPercent:    own.NplPercent,
		CarPercent:    own.CarPercent,
		NplSector:     rangeToProto(Median(npl)),
		CarSector:     rangeToProto(Median(car)),
	}
}
