package story

import (
	"testing"

	"github.com/voidarchive/ntx/internal/database/sqlc"
)

func TestLenderHealth(t *testing.T) {
	row := func(id int64, status, year, quarter string, npl, car float64) sqlc.ListSectorLenderMetricsRow {
		return sqlc.ListSectorLenderMetricsRow{
			CompanyID: id, Status: status, FiscalYear: year, Quarter: quarter, NplPercent: npl, CarPercent: car,
			PublishedDate: "2026-11-27", SourceUrl: "https://www.nrb.org.np/x",
		}
	}
	rows := []sqlc.ListSectorLenderMetricsRow{
		row(1, "A", "2083/84", "Q1", 4, 12),
		row(2, "A", "2083/84", "Q1", 8, 11),
		row(3, "D", "2083/84", "Q1", 90, -50),
		row(1, "A", "2082/83", "Q4", 3, 13),
		row(4, "A", "2082/83", "Q4", 5, 15),
	}
	h := lenderHealth(rows, 1)
	if h.GetPeriod() != "Q1 2083/84" || h.GetNplPercent() != 4 || h.GetCarPercent() != 12 ||
		h.GetPublishedDate() != "2026-11-27" || h.GetSourceUrl() != "https://www.nrb.org.np/x" {
		t.Errorf("newest row = %v", h)
	}
	// The delisted lender and the other quarter stay out.
	if n, c := h.GetNplSector(), h.GetCarSector(); n.GetMedian() != 6 || n.GetCount() != 2 || c.GetMedian() != 11.5 {
		t.Errorf("medians = %v, %v", n, c)
	}
	// A lender NRB last covered a quarter earlier is compared at that quarter.
	if h := lenderHealth(rows, 4); h.GetPeriod() != "Q4 2082/83" || h.GetNplSector().GetMedian() != 4 {
		t.Errorf("older row = %v", h)
	}
	if h := lenderHealth(rows, 9); h != nil {
		t.Errorf("no row should be unset, got %v", h)
	}
}
