package v1

import (
	"context"
	"errors"
	"strings"

	"connectrpc.com/connect/v2"

	"github.com/51open-net/tradenest/internal/module/trade"
	"github.com/51open-net/tradenest/internal/module/trade/model"
	tradev1 "github.com/51open-net/tradenest/pkg/gen/trade/v1"
)

func holdingError(err error) error {
	switch {
	case errors.Is(err, trade.ErrInvalidHolding):
		return connect.NewError(connect.CodeInvalidArgument, strings.TrimPrefix(err.Error(), trade.ErrInvalidHolding.Error()+": "))
	case errors.Is(err, trade.ErrHoldingNotFound):
		return connect.NewError(connect.CodeNotFound, "持仓不存在，请刷新后重试")
	case errors.Is(err, trade.ErrDuplicateHolding):
		return connect.NewError(connect.CodeAlreadyExists, "该券商下已有相同类型、代码和币种的持仓，请编辑已有持仓")
	default:
		return connect.NewError(connect.CodeInternal, "持仓操作失败，请稍后重试")
	}
}

func (s *TradeService) ListHoldings(ctx context.Context, _ *tradev1.ListHoldingsRequest) (*tradev1.ListHoldingsResponse, error) {
	userID, err := s.currentUser(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.trades.ListHoldings(ctx, userID)
	if err != nil {
		return nil, holdingError(err)
	}
	resp := &tradev1.ListHoldingsResponse{}
	for _, row := range rows {
		h := &tradev1.Holding{
			Broker: row.Broker,
			Id:     row.ID, AssetType: row.AssetType, Symbol: row.Symbol, Name: row.Name,
			Currency: row.Currency, Quantity: row.Quantity, CostPrice: row.CostPrice,
		}
		if row.CurrentPrice != nil {
			h.CurrentPrice = *row.CurrentPrice
			h.MarketValue, h.Profit, h.ReturnPercent = row.Valuation()
		}
		resp.Holdings = append(resp.Holdings, h)
	}
	return resp, nil
}

func (s *TradeService) SaveHolding(ctx context.Context, req *tradev1.SaveHoldingRequest) (*tradev1.SaveHoldingResponse, error) {
	userID, err := s.currentUser(ctx)
	if err != nil {
		return nil, err
	}
	d := model.Holding{
		Broker:    req.GetBroker(),
		AssetType: req.GetAssetType(), Symbol: req.GetSymbol(), Name: req.GetName(),
		Currency: req.GetCurrency(), Quantity: req.GetQuantity(), CostPrice: req.GetCostPrice(),
	}
	if price := req.GetCurrentPrice(); price != "" {
		d.CurrentPrice = &price
	}
	d.ID = req.GetId()
	id, err := s.trades.SaveHolding(ctx, userID, d)
	if err != nil {
		return nil, holdingError(err)
	}
	return &tradev1.SaveHoldingResponse{Id: id}, nil
}

func (s *TradeService) DeleteHolding(ctx context.Context, req *tradev1.DeleteHoldingRequest) (*tradev1.DeleteHoldingResponse, error) {
	userID, err := s.currentUser(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.trades.DeleteHolding(ctx, userID, req.GetId()); err != nil {
		return nil, holdingError(err)
	}
	return &tradev1.DeleteHoldingResponse{}, nil
}
