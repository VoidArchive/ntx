package company

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"connectrpc.com/connect"

	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
	"github.com/voidarchive/ntx/internal/database/sqlc"
	"github.com/voidarchive/ntx/internal/story"
)

func (s *CompanyService) GetCompany(
	ctx context.Context,
	req *connect.Request[ntxv1.GetCompanyRequest],
) (*connect.Response[ntxv1.GetCompanyResponse], error) {
	if req.Msg.Symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("symbol is required"))
	}

	company, err := s.queries.GetCompany(ctx, req.Msg.Symbol)
	if err != nil {
		return nil, connect.NewError(connect.CodeNotFound, err)
	}
	// The page's market cap is this count times the close, as the screener's is.
	ownership, err := s.queries.GetOwnership(ctx, company.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	out := companyToProto(company)
	out.ListedShares = nullInt64Ptr(ownership.ListedShares)
	return connect.NewResponse(&ntxv1.GetCompanyResponse{Company: out}), nil
}

func (s *CompanyService) ListCompanies(
	ctx context.Context,
	req *connect.Request[ntxv1.ListCompaniesRequest],
) (*connect.Response[ntxv1.ListCompaniesResponse], error) {
	sector := req.Msg.GetSector()
	query := req.Msg.GetQuery()

	const (
		defaultLimit int64 = 100
		maxLimit     int64 = 500
		maxQueryLen  int   = 100
	)

	if len(query) > maxQueryLen {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("query too long"))
	}

	limit := defaultLimit
	if req.Msg.Limit != nil {
		if *req.Msg.Limit <= 0 {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("limit must be positive"))
		}
		limit = min(int64(*req.Msg.Limit), maxLimit)
	}

	var offset int64
	if req.Msg.Offset != nil {
		if *req.Msg.Offset < 0 {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("offset must be non-negative"))
		}
		offset = int64(*req.Msg.Offset)
	}

	pattern := "%"
	if query != "" {
		pattern = "%" + query + "%"
	}

	// Sector filter (with optional query)
	if sector != ntxv1.Sector_SECTOR_UNSPECIFIED {
		sectorStr, ok := sectorEnumToDB(sector)
		if !ok {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("invalid sector"))
		}
		companies, err := s.queries.ListCompaniesBySector(ctx, sqlc.ListCompaniesBySectorParams{
			Sector: sectorStr,
			Symbol: pattern,
			Name:   pattern,
			Limit:  limit,
			Offset: offset,
		})
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, err)
		}

		return connect.NewResponse(&ntxv1.ListCompaniesResponse{
			Companies: companiesToProto(companies),
		}), nil
	}

	// No sector: query-only search, otherwise list all
	if query != "" {
		companies, err := s.queries.SearchCompanies(ctx, sqlc.SearchCompaniesParams{
			Symbol: pattern,
			Name:   pattern,
			Limit:  limit,
			Offset: offset,
		})
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, err)
		}

		return connect.NewResponse(&ntxv1.ListCompaniesResponse{
			Companies: companiesToProto(companies),
		}), nil
	}

	companies, err := s.queries.ListCompanies(ctx, sqlc.ListCompaniesParams{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&ntxv1.ListCompaniesResponse{
		Companies: listCompaniesRowsToProto(companies),
	}), nil
}

func (s *CompanyService) GetFundamentals(
	ctx context.Context,
	req *connect.Request[ntxv1.GetFundamentalsRequest],
) (*connect.Response[ntxv1.GetFundamentalsResponse], error) {
	if req.Msg.Symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("symbol is required"))
	}

	company, err := s.queries.GetCompany(ctx, req.Msg.Symbol)
	if err != nil {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("company not found"))
	}

	fundamentals, err := s.queries.ListFundamentalsByCompany(ctx, company.ID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	if len(fundamentals) == 0 {
		return connect.NewResponse(&ntxv1.GetFundamentalsResponse{}), nil
	}

	return connect.NewResponse(&ntxv1.GetFundamentalsResponse{
		Latest:  fundamentalToProto(fundamentals[0]),
		History: fundamentalsToProto(fundamentals),
	}), nil
}

func (s *CompanyService) GetSectorStats(
	ctx context.Context,
	req *connect.Request[ntxv1.GetSectorStatsRequest],
) (*connect.Response[ntxv1.GetSectorStatsResponse], error) {
	sector := req.Msg.GetSector()
	if sector == ntxv1.Sector_SECTOR_UNSPECIFIED {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("sector is required"))
	}

	sectorStr, ok := sectorEnumToDB(sector)
	if !ok {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("invalid sector"))
	}

	stats, err := s.queries.GetSectorStats(ctx, sectorStr)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&ntxv1.GetSectorStatsResponse{
		Stats: &ntxv1.SectorStats{
			Sector:       sector,
			CompanyCount: safeInt32(stats.CompanyCount),
			AvgEps:       nullFloat64(stats.AvgEps),
			AvgPeRatio:   nullFloat64(stats.AvgPeRatio),
			AvgBookValue: nullFloat64(stats.AvgBookValue),
		},
	}), nil
}

func (s *CompanyService) GetOwnership(
	ctx context.Context,
	req *connect.Request[ntxv1.GetOwnershipRequest],
) (*connect.Response[ntxv1.GetOwnershipResponse], error) {
	if req.Msg.Symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("symbol is required"))
	}

	ownership, err := s.queries.GetOwnershipBySymbol(ctx, req.Msg.Symbol)
	if err != nil {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("ownership data not found"))
	}

	return connect.NewResponse(&ntxv1.GetOwnershipResponse{
		Ownership: ownershipToProto(ownership),
	}), nil
}

func (s *CompanyService) GetCorporateActions(
	ctx context.Context,
	req *connect.Request[ntxv1.GetCorporateActionsRequest],
) (*connect.Response[ntxv1.GetCorporateActionsResponse], error) {
	if req.Msg.Symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("symbol is required"))
	}

	actions, err := s.queries.GetCorporateActionsBySymbol(ctx, req.Msg.Symbol)
	if err != nil {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("corporate actions not found"))
	}

	protoActions := make([]*ntxv1.CorporateAction, 0, len(actions))
	for _, a := range actions {
		protoActions = append(protoActions, corporateActionToProto(a))
	}

	return connect.NewResponse(&ntxv1.GetCorporateActionsResponse{
		Actions: protoActions,
	}), nil
}

func ownershipToProto(o sqlc.Ownership) *ntxv1.Ownership {
	return &ntxv1.Ownership{
		CompanyId:       o.CompanyID,
		ListedShares:    nullInt64Val(o.ListedShares),
		PublicShares:    nullInt64Val(o.PublicShares),
		PublicPercent:   nullFloat64Val(o.PublicPercent),
		PromoterShares:  nullInt64Val(o.PromoterShares),
		PromoterPercent: nullFloat64Val(o.PromoterPercent),
		UpdatedAt:       o.UpdatedAt.Format("2006-01-02 15:04:05"),
	}
}

func corporateActionToProto(a sqlc.CorporateAction) *ntxv1.CorporateAction {
	return &ntxv1.CorporateAction{
		Id:              a.ID,
		CompanyId:       a.CompanyID,
		FiscalYear:      a.FiscalYear,
		BonusPercentage: nullFloat64Val(a.BonusPercentage),
		RightPercentage: nullFloat64Ptr(a.RightPercentage),
		CashDividend:    nullFloat64Ptr(a.CashDividend),
		SubmittedDate:   nullStringVal(a.SubmittedDate),
	}
}

func nullInt64Val(ni sql.NullInt64) int64 {
	if !ni.Valid {
		return 0
	}
	return ni.Int64
}

func nullFloat64Val(nf sql.NullFloat64) float64 {
	if !nf.Valid {
		return 0
	}
	return nf.Float64
}

func nullFloat64Ptr(nf sql.NullFloat64) *float64 {
	if !nf.Valid {
		return nil
	}
	return &nf.Float64
}

func nullStringVal(ns sql.NullString) string {
	if !ns.Valid {
		return ""
	}
	return ns.String
}

func safeInt32(v int64) int32 {
	const maxInt32 = 1<<31 - 1
	if v > maxInt32 {
		return maxInt32
	}
	return int32(v) //nolint:gosec // bounds checked above
}

// ListScreener ratios each company's latest close against its latest quarterly
// row, as the strips and peers do; the rating is the worker's stored letter.
func (s *CompanyService) ListScreener(
	ctx context.Context,
	_ *connect.Request[ntxv1.ListScreenerRequest],
) (*connect.Response[ntxv1.ListScreenerResponse], error) {
	rows, err := s.queries.ListScreener(ctx, story.RatingVersion)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	// Every company's filings, so EPS and PE are priced as the story engine prices them.
	// shortcut: a few thousand rows parsed per request; store the trailing figure beside the rating when the screener feels slow.
	earningsRows, err := s.queries.ListEarningsRows(ctx, nil)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	quarterly := story.ByCompany(earningsRows)
	res := &ntxv1.ListScreenerResponse{
		Rows:        make([]*ntxv1.ScreenerRow, 0, len(rows)),
		RatingScale: story.RatingScale(),
	}
	usual := usualCloseDate(rows)
	for _, r := range rows {
		row := screenerRow(r, quarterly[r.ID])
		// A close from an earlier session has no change today.
		if row.CloseDate < usual {
			row.ChangePercent = nil
		}
		res.Rows = append(res.Rows, row)
	}
	return connect.NewResponse(res), nil
}

// usualCloseDate is the close date most rows share, the later one on a tie.
func usualCloseDate(rows []sqlc.ListScreenerRow) string {
	count := map[string]int{}
	usual := ""
	for _, r := range rows {
		if r.BusinessDate.Valid {
			count[r.BusinessDate.String]++
		}
	}
	for date, n := range count {
		if n > count[usual] || n == count[usual] && date > usual {
			usual = date
		}
	}
	return usual
}

// coverage says how many checks the stored letter rests on; "" when unrated.
func coverage(r sqlc.ListScreenerRow) string {
	if !r.Rating.Valid || r.Rating.String == "" {
		return ""
	}
	return fmt.Sprintf("%d of %d hold, %d evaluated", r.Holds.Int64, r.Total.Int64, r.Evaluated.Int64)
}

func screenerRow(r sqlc.ListScreenerRow, quarterly []sqlc.Fundamental) *ntxv1.ScreenerRow {
	row := &ntxv1.ScreenerRow{
		Symbol: r.Symbol,
		Name:   r.Name,
		Sector: SectorFromDB(r.Sector),
		Rating: r.Rating.String,
		// Each row names its own filing and close (ADR 0002); both are "" without one.
		Period: Period(
			sqlc.Fundamental{FiscalYear: r.FiscalYear.String, Quarter: r.Quarter.String, FiscalYearNp: r.FiscalYearNp},
		),
		CloseDate: r.BusinessDate.String,
	}
	row.RatingCoverage = coverage(r)
	if r.NplPercent.Valid {
		row.NplPercent = &r.NplPercent.Float64
		row.CarPercent = &r.CarPercent.Float64
		row.LenderMetricsPeriod = r.LenderQuarter.String + " " + r.LenderFiscalYear.String
		row.RatingCapReason = story.CapReason(story.Rating{
			Letter:    r.Rating.String,
			Holds:     safeInt32(r.Holds.Int64),
			Evaluated: safeInt32(r.Evaluated.Int64),
			Total:     safeInt32(r.Total.Int64),
		}, r.NplPercent.Float64, row.LenderMetricsPeriod)
	}
	// Trailing four-quarter EPS where it exists, else the annualized filing; the period says which.
	earnings, priced := story.LatestEarnings(quarterly)
	if priced {
		row.Eps = &earnings.EPS
		row.Period = earnings.Period
	}
	if r.Turnover.Valid {
		row.Turnover = &r.Turnover.Float64
	}
	if !r.ClosePrice.Valid {
		return row
	}
	close := r.ClosePrice.Float64
	row.Close = &close
	// Against the previous recorded close, as the home page's movers are; unset without one or on an ex-date.
	if r.PrevClose.Valid && r.PrevClose.Float64 != 0 {
		row.ChangePercent = story.DayChange(close, r.PrevClose.Float64)
	}
	if priced && earnings.EPS > 0 {
		pe := close / earnings.EPS
		row.Pe = &pe
	}
	if r.BookValue.Float64 > 0 {
		pb := close / r.BookValue.Float64
		row.Pb = &pb
	}
	// Both per share, so the division is return on the equity behind each share.
	if r.BookValue.Float64 > 0 && priced {
		roe := earnings.EPS * 100 / r.BookValue.Float64
		row.Roe = &roe
	}
	// Cash dividend is a percentage of the Rs 100 par, as in ListSectorYield.
	if cash := story.CashDividend(r.BonusPercentage, r.CashDividend, r.RightPercentage); cash != nil && close > 0 {
		y := *cash * 100 / close
		row.Yield = &y
	}
	if r.ListedShares.Valid {
		mc := close * float64(r.ListedShares.Int64)
		row.MarketCap = &mc
	}
	return row
}
