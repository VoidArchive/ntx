package price

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"connectrpc.com/connect"

	ntxv1 "github.com/voidarchive/ntx/gen/go/ntx/v1"
	"github.com/voidarchive/ntx/internal/database/sqlc"
)

func (s *PriceService) GetPrice(
	ctx context.Context,
	req *connect.Request[ntxv1.GetPriceRequest],
) (*connect.Response[ntxv1.GetPriceResponse], error) {
	if req.Msg.Symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("symbol is required"))
	}

	company, err := s.queries.GetCompany(ctx, req.Msg.Symbol)
	if err != nil {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("company not found"))
	}

	price, err := s.queries.GetLatestPrice(ctx, company.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return connect.NewResponse(&ntxv1.GetPriceResponse{}), nil
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&ntxv1.GetPriceResponse{
		Price: priceToProto(price),
	}), nil
}

func (s *PriceService) GetPriceHistory(
	ctx context.Context,
	req *connect.Request[ntxv1.GetPriceHistoryRequest],
) (*connect.Response[ntxv1.GetPriceHistoryResponse], error) {
	if req.Msg.Symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("symbol is required"))
	}

	company, err := s.queries.GetCompany(ctx, req.Msg.Symbol)
	if err != nil {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("company not found"))
	}

	days := 365
	if req.Msg.Days != nil && *req.Msg.Days > 0 {
		days = int(*req.Msg.Days)
	}

	prices, err := s.queries.ListPricesSince(ctx, sqlc.ListPricesSinceParams{
		CompanyID:    company.ID,
		BusinessDate: time.Now().In(nepalTime).AddDate(0, 0, -days).Format(time.DateOnly),
	})
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&ntxv1.GetPriceHistoryResponse{
		Prices: pricesToProto(prices),
	}), nil
}

func (s *PriceService) ListLatestPrices(
	ctx context.Context,
	req *connect.Request[ntxv1.ListLatestPricesRequest],
) (*connect.Response[ntxv1.ListLatestPricesResponse], error) {
	prices, err := s.queries.ListLatestPrices(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&ntxv1.ListLatestPricesResponse{
		Prices: pricesToProto(prices),
	}), nil
}
