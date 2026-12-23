package story

import (
	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
	"github.com/voidarchive/ntx/internal/database/sqlc"
)

// lenderHealth is a company's newest NRB row against the listed lenders of its sector at
// that same quarter; nil without a row. rows is one sector's, newest first. No Check reads it.
func lenderHealth(rows []sqlc.ListSectorLenderMetricsRow, companyID int64) *ntxv1.LenderHealth {
	var own *sqlc.ListSectorLenderMetricsRow
	for i := range rows {
		if rows[i].CompanyID == companyID {
			own = &rows[i]
			break
		}
	}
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
