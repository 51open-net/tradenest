package v1

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect/v2"

	"github.com/51open-net/tradenest/internal/module/market"
	"github.com/51open-net/tradenest/internal/module/market/model"
	"github.com/51open-net/tradenest/internal/module/user"
	marketv1 "github.com/51open-net/tradenest/pkg/gen/market/v1"
)

type MarketService struct {
	users  user.Service
	market market.Service
}

func NewMarketService(users user.Service, svc market.Service) *MarketService {
	return &MarketService{users: users, market: svc}
}

func (s *MarketService) ListWatchlist(ctx context.Context, _ *marketv1.ListWatchlistRequest) (*marketv1.Watchlist, error) {
	id, err := currentUserID(ctx, s.users)
	if err != nil {
		return nil, err
	}
	return s.watchlist(ctx, id, nil, nil)
}

func (s *MarketService) FollowStock(ctx context.Context, req *marketv1.FollowStockRequest) (*marketv1.Watchlist, error) {
	id, err := currentUserID(ctx, s.users)
	if err != nil {
		return nil, err
	}
	return s.watchlist(ctx, id, nil, s.market.Follow(ctx, id, req.GetSymbol()))
}

func (s *MarketService) UnfollowStock(ctx context.Context, req *marketv1.UnfollowStockRequest) (*marketv1.Watchlist, error) {
	id, err := currentUserID(ctx, s.users)
	if err != nil {
		return nil, err
	}
	return s.watchlist(ctx, id, nil, s.market.Unfollow(ctx, id, req.GetSymbol()))
}

func (s *MarketService) RefreshQuotes(ctx context.Context, _ *marketv1.RefreshQuotesRequest) (*marketv1.Watchlist, error) {
	id, err := currentUserID(ctx, s.users)
	if err != nil {
		return nil, err
	}
	failed, err := s.market.Refresh(ctx, id)
	return s.watchlist(ctx, id, failed, err)
}

func (s *MarketService) PullMinutes(ctx context.Context, req *marketv1.PullMinutesRequest) (*marketv1.PullMinutesResponse, error) {
	id, err := currentUserID(ctx, s.users)
	if err != nil {
		return nil, err
	}
	start, startErr := time.Parse(time.RFC3339, req.GetStart())
	end, endErr := time.Parse(time.RFC3339, req.GetEnd())
	if startErr != nil || endErr != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "请填写完整的起止时间")
	}
	rows, err := s.market.PullMinutes(ctx, id, req.GetSymbol(), start, end)
	switch {
	case errors.Is(err, market.ErrRange):
		return nil, connect.NewError(connect.CodeInvalidArgument, "请按分钟选择有效区间，结束时间不能晚于当前时间")
	case errors.Is(err, market.ErrSymbol):
		return nil, connect.NewError(connect.CodeInvalidArgument, "请选择已关注的股票")
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, "无法加载自选股票")
	}
	resp := &marketv1.PullMinutesResponse{}
	for _, r := range rows {
		row := &marketv1.MinuteResult{Symbol: r.Symbol, Count: int32(r.Count), Source: r.Source}
		if r.Err != nil {
			row.Error = "拉取或保存失败，请稍后重试"
		} else if r.Count > 0 {
			row.First = r.First.Format(time.RFC3339)
			row.Last = r.Last.Format(time.RFC3339)
		}
		resp.Results = append(resp.Results, row)
	}
	return resp, nil
}

func (s *MarketService) watchlist(ctx context.Context, id int64, failed []string, err error) (*marketv1.Watchlist, error) {
	switch {
	case errors.Is(err, market.ErrSymbol):
		return nil, connect.NewError(connect.CodeInvalidArgument, "请输入沪深 A 股六位代码、港股五位代码或美股字母代码")
	case errors.Is(err, market.ErrUnavailable):
		return nil, connect.NewError(connect.CodeUnavailable, "未获取到有效行情，请检查股票代码或稍后重试")
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, "自选行情保存失败，请稍后重试")
	}
	rows, err := s.market.List(ctx, id)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "无法加载自选行情，请稍后重试")
	}
	result := &marketv1.Watchlist{FailedSymbols: failed}
	for _, q := range rows {
		result.Quotes = append(result.Quotes, &marketv1.Quote{
			Symbol: q.Symbol, Name: q.Name, Currency: q.Currency,
			Price: q.Price, PreviousClose: q.PreviousClose, Open: q.Open, High: q.High, Low: q.Low,
			ChangePercent: q.ChangePercent, Volume: q.Volume,
			QuotedAt: q.OpenTime.In(model.ExchangeZone(q.Currency)).Format(time.RFC3339),
		})
	}
	return result, nil
}
