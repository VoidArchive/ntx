package portfolio

import (
	"database/sql"
	"testing"
	"time"

	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
	"github.com/voidarchive/ntx/internal/database/sqlc"
)

// The rough check from the brief: Rs 3.74 lakh on 2026-10-16 at Rs 16,000 a month
// reaches Rs 5 lakh around June 2027 at flat prices. One buy of Rs 3.5 lakh a year
// earlier makes the realised return 6.9% a year, which brings the month to May.
func goalBook(buy float64) (time.Time, sqlc.Rule, *ntxv1.GetPortfolioResponse) {
	today := time.Date(2026, 10, 16, 0, 0, 0, 0, time.UTC)
	r := defaults
	r.GoalRs, r.FundSipRs = 500000, 4000
	p := &ntxv1.GetPortfolioResponse{TotalValue: 374000}
	if buy > 0 {
		p.Holdings = []*ntxv1.Holding{{Symbol: "MEN", Transactions: []*ntxv1.Transaction{
			{Day: "2025-10-16", Kind: ntxv1.TransactionKind_TRANSACTION_KIND_BUY, Quantity: 500, Price: buy / 500},
			{Day: "2026-03-01", Kind: ntxv1.TransactionKind_TRANSACTION_KIND_BONUS, Quantity: 50},
		}}}
	}
	return today, r, p
}

func TestGoalStatesARangeNotAPoint(t *testing.T) {
	today, r, p := goalBook(350000)
	closes := map[string][]sqlc.ListMonthEndClosesRow{"MEN": {
		{Month: "2025-10", ClosePrice: sql.NullFloat64{Float64: 700, Valid: true}},
		{Month: "2026-03", ClosePrice: sql.NullFloat64{Float64: 720, Valid: true}},
	}}
	g := goal(today, r, p, closes)
	want := "You have Rs 3.74 lakh of your Rs 5.00 lakh goal. If you add Rs 16,000 a month (Rs 12,000 of shares, Rs 4,000 of fund units), " +
		"you reach it around June 2027 at today's prices, or around May 2027 if your holdings keep returning 6.9% a year, " +
		"as they have since 2025-10-16. Arithmetic on the latest close, not a forecast."
	if g.GetOpening() != want {
		t.Errorf("got  %q\nwant %q", g.GetOpening(), want)
	}
	if g.GetContributedRs() != 350000 || g.GetMonthlyRs() != 16000 || g.GetFlatMonth() != "June 2027" ||
		g.GetReturnMonth() != "May 2027" {
		t.Errorf("goal %v", g)
	}
}

// Thirteen month ends from the first buy to today; the bonus lifts the shares priced
// at the carried-forward close, and the last point is today's value. The band runs
// from this month to the flat month with both paths at every point.
func TestGoalSeriesAndBand(t *testing.T) {
	today, r, p := goalBook(350000)
	closes := map[string][]sqlc.ListMonthEndClosesRow{"MEN": {
		{Month: "2025-10", ClosePrice: sql.NullFloat64{Float64: 700, Valid: true}},
		{Month: "2026-03", ClosePrice: sql.NullFloat64{Float64: 720, Valid: true}},
	}}
	g := goal(today, r, p, closes)
	// Thirteen month ends from the first buy to today; the bonus lifts the shares
	// priced at the carried-forward close, and the last point is today's value.
	s := g.GetSeries()
	if len(s) != 13 || s[0].GetMonth() != "2025-10" || s[0].GetValueRs() != 350000 ||
		s[0].GetContributedRs() != 350000 {
		t.Fatalf("series %v", s)
	}
	if s[2].GetValueRs() != 350000 || s[5].GetValueRs() != 550*720 || s[12].GetValueRs() != 374000 ||
		s[12].GetMonth() != "2026-10" {
		t.Errorf("series %v %v %v", s[2], s[5], s[12])
	}
	// The band runs from this month to the flat month, both paths at every point.
	b := g.GetBand()
	if len(b) != 9 || b[0].GetMonth() != "2026-10" || b[0].GetFlatRs() != 374000 ||
		b[8].GetFlatRs() != 374000+8*16000 ||
		b[7].GetWithReturnRs() < 500000 ||
		b[6].GetWithReturnRs() >= 500000 {
		t.Errorf("band %v", b)
	}
}

func TestGoalSentencesForTheEdges(t *testing.T) {
	today, r, p := goalBook(0)
	flatOnly := "You have Rs 3.74 lakh of your Rs 5.00 lakh goal. If you add Rs 16,000 a month (Rs 12,000 of shares, Rs 4,000 of fund units), " +
		"you reach it around June 2027 at today's prices. Arithmetic on the latest close, not a forecast."
	if got := goal(today, r, p, nil).GetOpening(); got != flatOnly {
		t.Errorf("no transactions: %q", got)
	}

	past := &ntxv1.GetPortfolioResponse{TotalValue: 521000}
	if got, want := goal(
		today,
		r,
		past,
		nil,
	).GetOpening(),
		"You have Rs 5.21 lakh, past your Rs 5.00 lakh goal."; got != want {
		t.Errorf("past: %q", got)
	}

	none := r
	none.MonthlyBudgetRs, none.FundSipRs = 0, 0
	if got, want := goal(
		today,
		none,
		p,
		nil,
	).GetOpening(),
		"You have Rs 3.74 lakh of your Rs 5.00 lakh goal. Add a monthly amount to your rules to see a date."; got != want {
		t.Errorf("no monthly: %q", got)
	}

	slow := r
	slow.MonthlyBudgetRs, slow.FundSipRs = 100, 0
	if got, want := goal(
		today,
		slow,
		p,
		nil,
	).GetOpening(),
		"You have Rs 3.74 lakh of your Rs 5.00 lakh goal. If you add Rs 100 a month, "+
			"it is more than ten years away at today's prices. Arithmetic on the latest close, not a forecast."; got != want {
		t.Errorf("slow: %q", got)
	}

	_, _, lost := goalBook(400000)
	if got, want := goal(
		today,
		r,
		lost,
		nil,
	).GetOpening(),
		"You have Rs 3.74 lakh of your Rs 5.00 lakh goal. If you add Rs 16,000 a month "+
			"(Rs 12,000 of shares, Rs 4,000 of fund units), you reach it around June 2027 at today's prices, or later if your "+
			"holdings keep losing 6.5% a year, as they have since 2025-10-16. Arithmetic on the latest close, not a forecast."; got != want {
		t.Errorf("negative: %q", got)
	}
}

// A row stored with a future date once walked the months for ever, past the one it ends on.
func TestGoalSeriesEndsWithAFutureFirstTransaction(t *testing.T) {
	today, r, p := goalBook(0)
	p.Holdings = []*ntxv1.Holding{{Symbol: "MEN", Transactions: []*ntxv1.Transaction{
		{Day: "2027-02-01", Kind: ntxv1.TransactionKind_TRANSACTION_KIND_BUY, Quantity: 100, Price: 600},
	}}}
	g := goal(today, r, p, nil)
	if s := g.GetSeries(); len(s) != 1 || s[0].GetMonth() != "2026-10" || s[0].GetValueRs() != 374000 {
		t.Errorf("series %v", s)
	}
	if g.ReturnPercent != nil {
		t.Errorf("a return of %v on money not yet paid", g.GetReturnPercent())
	}
}

// Most of the money went in weeks ago, so its return is not a yearly rate: one date, no
// band, and the reason. The first purchase being a year old does not change that.
func TestGoalKeepsAYoungReturnOffTheYearlyRate(t *testing.T) {
	today, r, p := goalBook(10000)
	p.Holdings[0].Transactions = append(p.Holdings[0].Transactions, &ntxv1.Transaction{
		Day: "2026-09-10", Kind: ntxv1.TransactionKind_TRANSACTION_KIND_BUY, Quantity: 500, Price: 680,
	})
	g := goal(today, r, p, nil)
	want := "You have Rs 3.74 lakh of your Rs 5.00 lakh goal. If you add Rs 16,000 a month (Rs 12,000 of shares, " +
		"Rs 4,000 of fund units), you reach it around June 2027 at today's prices. A yearly return is shown once your " +
		"money has been invested for a year on average. Arithmetic on the latest close, not a forecast."
	if g.GetOpening() != want || g.ReturnPercent != nil || g.GetReturnMonth() != "" || len(g.GetBand()) != 0 ||
		g.GetFlatMonth() != "June 2027" {
		t.Errorf("goal %v", g)
	}
}
