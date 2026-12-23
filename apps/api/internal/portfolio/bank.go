package portfolio

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect"

	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
	"github.com/voidarchive/ntx/internal/database/sqlc"
	"github.com/voidarchive/ntx/internal/fiscal"
)

const (
	fromNRB   = "Nepal Rastra Bank"
	fromOwner = "you typed"
)

// bankFigures are a lender's figures in the order they are shown and ruled on.
var bankFigures = []string{"npl_percent", "car_percent", "distributable_profit", "loan_growth_percent"}

// bankQuarter is one quarter of a lender's figures, by metric. typedURL is the filing of
// the owner's row for it, if there is one.
type bankQuarter struct {
	filing
	figures  map[string]*ntxv1.BankFigure
	typedURL string
}

func (b bankQuarter) value(metric string) *float64 {
	f, ok := b.figures[metric]
	if !ok {
		return nil
	}
	return &f.Value
}

// bankQuarters lays the owner's rows over what Nepal Rastra Bank published, figure by
// figure: a typed figure wins for its quarter, and a blank one leaves the published one
// standing. Nothing is written back, so the owner's rows and their export stay as typed.
// By company, each oldest first.
func bankQuarters(typed []sqlc.ListBankMetricsRow, published []sqlc.LenderMetric) map[int64][]bankQuarter {
	byRank := map[int64]map[int]bankQuarter{}
	at := func(company int64, year, quarter string) (bankQuarter, bool) {
		y, err := fiscal.ParseYear(year)
		if err != nil {
			return bankQuarter{}, false
		}
		q, err := fiscal.ParseQuarter(quarter)
		if err != nil || q == fiscal.Annual {
			return bankQuarter{}, false
		}
		f := filing{year: y, quarter: q}
		if byRank[company] == nil {
			byRank[company] = map[int]bankQuarter{}
		}
		if b, ok := byRank[company][f.rank()]; ok {
			return b, true
		}
		return bankQuarter{filing: f, figures: map[string]*ntxv1.BankFigure{}}, true
	}
	put := func(b bankQuarter, metric string, v sql.NullFloat64, from, day, url string) {
		if !v.Valid {
			return
		}
		b.figures[metric] = &ntxv1.BankFigure{
			Metric: metric, Label: metrics[metric].label, Value: v.Float64, Unit: metrics[metric].unit,
			Period: b.period(), PublishedDate: day, SourceName: from, SourceUrl: url, Typed: from == fromOwner,
		}
	}
	for _, m := range published {
		b, ok := at(m.CompanyID, m.FiscalYear, m.Quarter)
		if !ok {
			continue
		}
		put(b, "npl_percent", nullable(&m.NplPercent), fromNRB, m.PublishedDate, m.SourceUrl)
		put(b, "car_percent", nullable(&m.CarPercent), fromNRB, m.PublishedDate, m.SourceUrl)
		byRank[m.CompanyID][b.rank()] = b
	}
	for _, m := range typed {
		b, ok := at(m.CompanyID, m.FiscalYear, m.Quarter)
		if !ok {
			continue
		}
		b.typedURL = m.SourceUrl
		put(b, "npl_percent", m.NplPercent, fromOwner, m.PublishedDate, m.SourceUrl)
		put(b, "car_percent", m.CarPercent, fromOwner, m.PublishedDate, m.SourceUrl)
		put(b, "loan_growth_percent", m.LoanGrowthPercent, fromOwner, m.PublishedDate, m.SourceUrl)
		put(b, "distributable_profit", m.DistributableProfit, fromOwner, m.PublishedDate, m.SourceUrl)
		byRank[m.CompanyID][b.rank()] = b
	}
	out := map[int64][]bankQuarter{}
	for company, quarters := range byRank {
		for _, rank := range slices.Sorted(maps.Keys(quarters)) {
			out[company] = append(out[company], quarters[rank])
		}
	}
	return out
}

func (s *Service) bankQuarters(ctx context.Context) (map[int64][]bankQuarter, error) {
	typed, err := s.queries.ListBankMetrics(ctx)
	if err != nil {
		return nil, err
	}
	published, err := s.queries.ListLenderMetrics(ctx)
	if err != nil {
		return nil, err
	}
	return bankQuarters(typed, published), nil
}

// lastKnown is the newest quarter's figure for a metric, nil when there is none.
func lastKnown(bank []bankQuarter, metric string) *ntxv1.BankFigure {
	for _, b := range slices.Backward(bank) {
		if f, ok := b.figures[metric]; ok {
			return f
		}
	}
	return nil
}

// bankSeries is a bank metric by quarter, oldest first. A quarter the exchange has a
// filing for but nobody gives the figure for is a missing point, so the gate reads
// Needs data for that quarter rather than judging an older one.
func bankSeries(fundamentals []sqlc.Fundamental, bank []bankQuarter, metric string) []point {
	byRank := map[int]point{}
	for _, b := range bank {
		p := point{Period: b.period(), Source: b.typedURL, Missing: true}
		if f, ok := b.figures[metric]; ok {
			p.Value, p.Missing, p.Source, p.SourceName = f.Value, false, f.SourceUrl, f.SourceName
		}
		byRank[b.rank()] = p
	}
	for _, f := range filings(fundamentals) {
		if _, ok := byRank[f.rank()]; !ok && f.quarter != fiscal.Annual {
			byRank[f.rank()] = point{Period: f.period(), Missing: true}
		}
	}
	return everyQuarter(byRank)
}

func (s *Service) UpsertBankMetric(
	ctx context.Context,
	req *connect.Request[ntxv1.UpsertBankMetricRequest],
) (*connect.Response[ntxv1.UpsertBankMetricResponse], error) {
	m := req.Msg.GetMetric()
	c, err := s.queries.GetCompany(ctx, normSymbol(m.GetSymbol()))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("no company %q", m.GetSymbol()))
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	y, q, err := validBankMetric(m)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	row, err := s.queries.UpsertBankMetric(ctx, sqlc.UpsertBankMetricParams{
		CompanyID: c.ID, FiscalYear: y.String(), Quarter: q.String(),
		NplPercent:          nullable(m.NplPercent),
		CarPercent:          nullable(m.CarPercent),
		LoanGrowthPercent:   nullable(m.LoanGrowthPercent),
		DistributableProfit: nullable(m.DistributableProfit),
		PublishedDate:       m.GetPublishedDate(),
		SourceUrl:           strings.TrimSpace(m.GetSourceUrl()),
	})
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(&ntxv1.UpsertBankMetricResponse{Metric: bankToProto(c.Symbol, row)}), nil
}

// validBankMetric refuses a row without its full provenance (ADR 0002): a fiscal
// year, a quarter, the filing date, an http(s) source, and at least one figure.
func validBankMetric(m *ntxv1.BankMetric) (fiscal.Year, fiscal.Quarter, error) {
	y, err := fiscal.ParseYear(m.GetFiscalYear())
	if err != nil {
		return 0, 0, err
	}
	q, err := fiscal.ParseQuarter(m.GetQuarter())
	if err != nil || q == fiscal.Annual {
		return 0, 0, fmt.Errorf("a bank row names one quarter, Q1 to Q4, not %q", m.GetQuarter())
	}
	if _, err := time.Parse(time.DateOnly, m.GetPublishedDate()); err != nil {
		return 0, 0, errors.New("a bank row needs the date the filing was published")
	}
	u, err := url.Parse(strings.TrimSpace(m.GetSourceUrl()))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return 0, 0, errors.New("a bank row needs the filing's URL as its source")
	}
	if m.NplPercent == nil && m.CarPercent == nil && m.LoanGrowthPercent == nil && m.DistributableProfit == nil {
		return 0, 0, errors.New("a bank row needs at least one figure")
	}
	return y, q, nil
}

func nullable(v *float64) sql.NullFloat64 {
	if v == nil {
		return sql.NullFloat64{}
	}
	return sql.NullFloat64{Float64: *v, Valid: true}
}

func optional(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	return &v.Float64
}

func bankToProto(symbol string, m sqlc.BankMetric) *ntxv1.BankMetric {
	return &ntxv1.BankMetric{
		Symbol: symbol, FiscalYear: m.FiscalYear, Quarter: m.Quarter,
		NplPercent:          optional(m.NplPercent),
		CarPercent:          optional(m.CarPercent),
		LoanGrowthPercent:   optional(m.LoanGrowthPercent),
		DistributableProfit: optional(m.DistributableProfit),
		PublishedDate:       m.PublishedDate,
		SourceUrl:           m.SourceUrl,
	}
}

// storyFigures is every bank figure of one holding, oldest quarter first. A published figure
// stays listed beside the one the owner typed for the same quarter.
func (s *Service) storyFigures(ctx context.Context, h *ntxv1.Holding) ([]*ntxv1.BankFigure, error) {
	if h.GetIsFund() {
		return nil, nil
	}
	c, err := s.queries.GetCompany(ctx, h.GetSymbol())
	if err != nil {
		return nil, err
	}
	typed, err := s.queries.ListBankMetrics(ctx)
	if err != nil {
		return nil, err
	}
	published, err := s.queries.ListLenderMetrics(ctx)
	if err != nil {
		return nil, err
	}
	quarters := slices.Concat(bankQuarters(typed, nil)[c.ID], bankQuarters(nil, published)[c.ID])
	slices.SortStableFunc(quarters, func(a, b bankQuarter) int { return cmp.Compare(a.rank(), b.rank()) })
	return figuresOf(quarters), nil
}

// figuresOf lists quarters figure by figure.
func figuresOf(quarters []bankQuarter) []*ntxv1.BankFigure {
	var out []*ntxv1.BankFigure
	for _, q := range quarters {
		for _, metric := range bankFigures {
			if f, ok := q.figures[metric]; ok {
				out = append(out, f)
			}
		}
	}
	return out
}
