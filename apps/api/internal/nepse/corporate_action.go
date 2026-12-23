package nepse

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/voidarchive/go-nepse"

	"github.com/voidarchive/ntx/internal/fiscal"
)

// Dividend represents dividend data from NEPSE.
// Uses the Dividends API which has complete data (bonus + cash).
type Dividend struct {
	CompanyID       int64
	NoticeID        int64   // Dividend.ID: the application record, unique across companies and growing with time
	FiscalYear      string  // AD format: "2024-2025"
	BonusPercentage float64 // Bonus share percentage
	RightPercentage *float64
	CashDividend    *float64
	SubmittedDate   string // YYYY-MM-DD; "" when the exchange gives no date for the notice
	NoticeHeadline  string // Verbatim from the dividend notice
	NoticeBody      string
	NoticeURL       string // Filing path as NEPSE gives it; "" when no single corporate action matches
}

// Dividends fetches dividend history for a company using the Dividends API.
// This replaces CorporateActions as it provides complete data including cash dividends.
func (c *Client) Dividends(ctx context.Context, companyID int32) ([]Dividend, error) {
	dividends, err := c.api.Dividends(ctx, companyID)
	if err != nil {
		return nil, fmt.Errorf("fetch dividends: %w", err)
	}

	// The dividend feed has no filing path and leaves modifiedDate empty; only corporate actions carry them.
	// Losing both is better than losing the dividend, so a failure here is not fatal.
	actions, err := c.api.CorporateActions(ctx, companyID)
	if err != nil {
		slog.Warn(
			"corporate actions unavailable, notice dates and paths left empty",
			"company_id",
			companyID,
			"err",
			err,
		)
	}

	var result []Dividend
	for _, d := range dividends {
		// Skip entries without dividend notice
		if d.CompanyNews == nil || d.CompanyNews.DividendsNotice == nil {
			continue
		}

		dn := d.CompanyNews.DividendsNotice
		// Skip entries without fiscal year
		if dn.FinancialYear == nil || dn.FinancialYear.FYName == "" {
			continue
		}
		action := matchAction(*dn, actions)

		div := Dividend{
			CompanyID:       int64(companyID),
			NoticeID:        int64(d.ID),
			FiscalYear:      dn.FinancialYear.FYName,
			BonusPercentage: dn.BonusShare,
			SubmittedDate:   calendarDay(cmp.Or(d.ModifiedDate, action.SubmittedDate)),
			NoticeHeadline:  d.CompanyNews.NewsHeadline,
			NoticeBody:      d.CompanyNews.NewsBody,
			NoticeURL:       action.FilePath,
		}

		if dn.RightShare > 0 {
			div.RightPercentage = &dn.RightShare
		}
		if dn.CashDividend > 0 {
			div.CashDividend = &dn.CashDividend
		}

		result = append(result, div)
	}
	return result, nil
}

// matchAction finds the bonus approval that belongs to a dividend notice, or a
// zero action when none or several fit. The approval's fiscal year alone does not
// identify it: older ones carry the year after the dividend's, so half the
// matches by year would date a dividend before its fiscal year had ended.
// Cash-only dividends have no corporate action.
func matchAction(dn nepse.DividendNotice, actions []nepse.CorporateAction) nepse.CorporateAction {
	year, err := fiscal.ParseFilingYear(dn.FinancialYear.FYNameNepali, dn.FinancialYear.FYName)
	if err != nil || dn.BonusShare <= 0 {
		return nepse.CorporateAction{}
	}
	end, err := year.End()
	if err != nil {
		return nepse.CorporateAction{}
	}
	var match nepse.CorporateAction
	found := 0
	for _, a := range actions {
		y, err := fiscal.ParseYear(a.FiscalYear)
		if err != nil || (y != year && y != year+1) ||
			math.Abs(a.BonusPercentage-dn.BonusShare) > 0.01 ||
			calendarDay(a.SubmittedDate) <= end.Format(time.DateOnly) {
			continue
		}
		match = a
		found++
	}
	if found != 1 {
		return nepse.CorporateAction{}
	}
	return match
}

// calendarDay cuts a NEPSE timestamp ("2026-09-29T15:56:13.653") to its date.
func calendarDay(s string) string {
	return s[:min(len(s), len(time.DateOnly))]
}
