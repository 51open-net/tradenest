package v1

import (
	"context"
	"errors"
	"strings"
	"time"

	"connectrpc.com/connect/v2"

	"github.com/51open-net/tradenest/internal/module/trade"
	"github.com/51open-net/tradenest/internal/module/trade/model"
	"github.com/51open-net/tradenest/internal/module/user"
	tradev1 "github.com/51open-net/tradenest/pkg/gen/trade/v1"
)

type TradeService struct {
	users  user.Service
	trades trade.Service
}

func NewTradeService(users user.Service, trades trade.Service) *TradeService {
	return &TradeService{users: users, trades: trades}
}

func (s *TradeService) currentUser(ctx context.Context) (int64, error) {
	return currentUserID(ctx, s.users)
}

func (s *TradeService) ListBrokers(ctx context.Context, _ *tradev1.ListBrokersRequest) (*tradev1.ListBrokersResponse, error) {
	id, err := s.currentUser(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.trades.ListBrokers(ctx, id)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "无法加载券商，请稍后重试")
	}
	resp := &tradev1.ListBrokersResponse{}
	for _, row := range rows {
		resp.Brokers = append(resp.Brokers, &tradev1.Broker{Name: row.Name, Holdings: row.Holdings, Trades: row.Trades})
	}
	return resp, nil
}

func (s *TradeService) CreateTrade(ctx context.Context, req *tradev1.CreateTradeRequest) (*tradev1.CreateTradeResponse, error) {
	id, err := s.currentUser(ctx)
	if err != nil {
		return nil, err
	}
	at := time.Now()
	if req.GetTradedAt() != "" {
		at, err = time.Parse(time.RFC3339, req.GetTradedAt())
		if err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, "成交时间无效")
		}
	}
	record, err := s.trades.Create(ctx, id, model.Details{
		Broker: req.GetBroker(),
		Symbol: req.GetSymbol(), Name: req.GetName(), Currency: req.GetCurrency(), AssetType: req.GetAssetType(),
		Action: model.Action(req.GetAction()), Price: req.GetPrice(), Quantity: req.GetQuantity(),
		Strategy: req.GetStrategy(), TradedAt: at,
	})
	if errors.Is(err, trade.ErrInvalidTrade) {
		return nil, connect.NewError(connect.CodeInvalidArgument, strings.TrimPrefix(err.Error(), trade.ErrInvalidTrade.Error()+": "))
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "交易保存失败，请稍后重试")
	}
	return &tradev1.CreateTradeResponse{Record: tradeRow(record)}, nil
}

func (s *TradeService) ImportTrades(ctx context.Context, req *tradev1.ImportTradesRequest) (*tradev1.ImportTradesResponse, error) {
	id, err := s.currentUser(ctx)
	if err != nil {
		return nil, err
	}
	result, err := s.trades.Import(ctx, id, req.GetSource(), req.GetFile(), req.GetConfirm())
	if errors.Is(err, trade.ErrInvalidTrade) {
		return nil, connect.NewError(connect.CodeInvalidArgument, strings.TrimPrefix(err.Error(), trade.ErrInvalidTrade.Error()+": "))
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "交易导入失败，请稍后重试")
	}
	return &tradev1.ImportTradesResponse{Eligible: int32(result.Eligible), Skipped: int32(result.Skipped), Imported: int32(result.Imported), Preview: tradeRows(result.Preview)}, nil
}

func (s *TradeService) ListTrades(ctx context.Context, req *tradev1.ListTradesRequest) (*tradev1.ListTradesResponse, error) {
	id, err := s.currentUser(ctx)
	if err != nil {
		return nil, err
	}
	result, err := s.trades.List(ctx, id, trade.ListOptions{
		Broker: req.GetBroker(),
		Page:   int64(req.GetPage()), PageSize: int64(req.GetPageSize()),
		Symbol: req.GetSymbol(), Action: model.Action(req.GetAction()),
	})
	if errors.Is(err, trade.ErrInvalidTrade) {
		return nil, connect.NewError(connect.CodeInvalidArgument, "筛选条件无效")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "无法加载交易记录，请稍后重试")
	}
	return &tradev1.ListTradesResponse{
		Records: tradeRows(result.Records), Total: result.Total,
		Page: int32(result.Page), PageSize: int32(result.PageSize),
	}, nil
}

func tradeRows(records []*model.Trade) []*tradev1.Trade {
	result := make([]*tradev1.Trade, 0, len(records))
	for _, r := range records {
		result = append(result, tradeRow(r))
	}
	return result
}

func tradeRow(r *model.Trade) *tradev1.Trade {
	return &tradev1.Trade{Id: r.ID, Name: r.Name, Broker: r.Broker, Symbol: r.Symbol, AssetType: r.AssetType, Action: string(r.Action),
		Price: r.Price, Quantity: r.Quantity, TradedAt: r.TradedAt.Format(time.RFC3339Nano), Market: r.Market,
		Currency: r.Currency, Source: r.Source, TimeZone: r.TimeZone}
}
