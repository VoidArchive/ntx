package nepse

import (
	"testing"

	"github.com/voidarchive/go-nepse"
)

// NABIL's bonus approvals as NEPSE returned them on 2026-12-23. The two older
// ones carry the fiscal year after the dividend's.
func TestMatchActionDatesANoticeByItsBonus(t *testing.T) {
	actions := []nepse.CorporateAction{
		{FiscalYear: "2082-2083", BonusPercentage: 5, SubmittedDate: "2026-09-29T15:56:13.653"},
		{FiscalYear: "2079-2080", BonusPercentage: 18.5, SubmittedDate: "2023-01-01T16:44:36.527"},
		{FiscalYear: "2078-2079", BonusPercentage: 33.6, SubmittedDate: "2021-12-31T12:44:14.027"},
	}
	twice := append(actions[:1:1], nepse.CorporateAction{
		FiscalYear: "2082-2083", BonusPercentage: 5, SubmittedDate: "2026-11-01T10:00:00",
	})
	for _, tt := range []struct {
		name, np, gregorian string
		bonus               float64
		actions             []nepse.CorporateAction
		want                string
	}{
		{"same year label", "2082-2083", "2025-2026", 5, actions, "2026-09-29"},
		{"label a year later", "2078-2079", "2021-2022", 18.5, actions, "2023-01-01"},
		{"cash only: the 2079-2080 approval is another year's", "2079-2080", "2022-2023", 0, actions, ""},
		{"no approval of that size", "2082-2083", "2025-2026", 7, actions, ""},
		{"two approvals fit", "2082-2083", "2025-2026", 5, twice, ""},
	} {
		dn := nepse.DividendNotice{
			BonusShare:    tt.bonus,
			FinancialYear: &nepse.FinancialYear{FYName: tt.gregorian, FYNameNepali: tt.np},
		}
		if got := calendarDay(matchAction(dn, tt.actions).SubmittedDate); got != tt.want {
			t.Errorf("%s: date %q, want %q", tt.name, got, tt.want)
		}
	}
}
