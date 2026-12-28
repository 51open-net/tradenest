package server

import (
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"github.com/samber/do/v2"

	"github.com/51open-net/tradenest/internal/config"
	"github.com/51open-net/tradenest/internal/module/market"
	marketmodel "github.com/51open-net/tradenest/internal/module/market/model"
	"github.com/51open-net/tradenest/internal/module/trade"
	"github.com/51open-net/tradenest/internal/module/trade/model"
	"github.com/51open-net/tradenest/internal/module/user"
	"github.com/51open-net/tradenest/pkg/gen/market/v1/marketv1connect"
	"github.com/51open-net/tradenest/pkg/gen/trade/v1/tradev1connect"
)

func TestTradeRoutes(t *testing.T) {
	ctrl := gomock.NewController(t)
	users := user.NewMockService(ctrl)
	trades := trade.NewMockService(ctrl)
	markets := market.NewMockService(ctrl)
	i := do.New()
	defer i.Shutdown()
	do.ProvideValue(i, config.Config{})
	do.ProvideValue[user.Service](i, users)
	do.ProvideValue[trade.Service](i, trades)
	do.ProvideValue[market.Service](i, markets)
	handler, err := Route(i, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	post := func(path, body string, authenticated bool, code int, want string) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if authenticated {
			r.AddCookie(&http.Cookie{Name: "tradenest_session", Value: "session"})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != code || !strings.Contains(w.Body.String(), want) {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
	const upload = tradev1connect.TradeServiceImportTradesProcedure
	const list = tradev1connect.TradeServiceListTradesProcedure
	post(upload, "{}", false, 401, "unauthenticated")
	post(list, "{}", false, 401, "unauthenticated")
	const create = tradev1connect.TradeServiceCreateTradeProcedure
	post(create, "{}", false, 401, "unauthenticated")

	session := user.Session{}
	session.User.ID = 7
	for _, path := range []string{
		marketv1connect.MarketServiceListWatchlistProcedure,
		marketv1connect.MarketServiceFollowStockProcedure,
		marketv1connect.MarketServiceUnfollowStockProcedure,
		marketv1connect.MarketServiceRefreshQuotesProcedure,
		marketv1connect.MarketServicePullMinutesProcedure,
		marketv1connect.MarketServiceGetKLinesProcedure,
	} {
		post(path, "{}", false, 401, "unauthenticated")
	}
	users.EXPECT().Current(gomock.Any(), "session").Return(session, nil)
	markets.EXPECT().GetKLines(gomock.Any(), int64(7), "AAPL", "2025-07-07").Return(market.KLines{
		Day: &marketmodel.DayKLine{OpenTime: time.Date(2025, 7, 7, 4, 0, 0, 0, time.UTC), Close: "120"},
	}, nil)
	post(marketv1connect.MarketServiceGetKLinesProcedure, `{"symbol":"AAPL","date":"2025-07-07"}`, true, 200, `"provisional":true`)
	users.EXPECT().Current(gomock.Any(), "session").Return(session, nil)
	markets.EXPECT().Follow(gomock.Any(), int64(7), "?").Return(market.ErrSymbol)
	post(marketv1connect.MarketServiceFollowStockProcedure, `{"symbol":"?"}`, true, 400, "invalid_argument")
	users.EXPECT().Current(gomock.Any(), "session").Return(session, nil)
	markets.EXPECT().Refresh(gomock.Any(), int64(7)).Return([]string{"US.AAPL"}, nil)
	markets.EXPECT().List(gomock.Any(), int64(7)).Return(nil, nil)
	post(marketv1connect.MarketServiceRefreshQuotesProcedure, "{}", true, 200, "US.AAPL")
	const brokers = tradev1connect.TradeServiceListBrokersProcedure
	post(brokers, "{}", false, 401, "unauthenticated")
	users.EXPECT().Current(gomock.Any(), "session").Return(session, nil)
	trades.EXPECT().ListBrokers(gomock.Any(), int64(7)).Return([]model.Broker{{Name: "东方财富", Holdings: 1, Trades: 2}}, nil)
	post(brokers, "{}", true, 200, "东方财富")
	users.EXPECT().Current(gomock.Any(), "session").Return(session, nil).Times(5)
	d := model.Details{Symbol: "510300", AssetType: "etf", Currency: "CNY", Price: "1.25", Quantity: 100, Action: model.ActionBuy, TradedAt: time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC)}
	const buy = `{"symbol":"510300","assetType":"etf","currency":"CNY","price":"1.25","quantity":"100","action":"buy","tradedAt":"2026-01-01T01:00:00Z"}`
	trades.EXPECT().Create(gomock.Any(), int64(7), d).Return(&model.Trade{Details: d}, nil)
	post(create, buy, true, 200, `"assetType":"etf"`)
	d.Action = model.ActionSell
	trades.EXPECT().Create(gomock.Any(), int64(7), d).Return(nil, fmt.Errorf("%w: 持仓不足", trade.ErrInvalidTrade))
	post(create, strings.Replace(buy, "buy", "sell", 1), true, 400, "持仓不足")
	file := []byte("sample")
	row := &model.Trade{Source: "futu", Details: model.Details{Symbol: "01234"}}
	for _, confirm := range []bool{false, true} {
		result := trade.ImportResult{Eligible: 1}
		want := "01234"
		if confirm {
			result.Imported = 1
			want = "imported"
		} else {
			result.Preview = []*model.Trade{row}
		}
		trades.EXPECT().Import(gomock.Any(), int64(7), "futu", file, confirm).Return(result, nil)
		body := fmt.Sprintf("{\"source\":\"futu\",\"file\":%q,\"confirm\":%t}", base64.StdEncoding.EncodeToString(file), confirm)
		post(upload, body, true, 200, want)
	}
	trades.EXPECT().List(gomock.Any(), int64(7), trade.ListOptions{Page: 2, PageSize: 10}).Return(trade.ListResult{
		Records: []*model.Trade{row}, Page: 2, PageSize: 10, Total: 11,
	}, nil)
	post(list, `{"page":2,"pageSize":10}`, true, 200, `"total":"11"`)

	const saveHolding = tradev1connect.TradeServiceSaveHoldingProcedure
	const listHoldings = tradev1connect.TradeServiceListHoldingsProcedure
	const deleteHolding = tradev1connect.TradeServiceDeleteHoldingProcedure
	for _, path := range []string{saveHolding, listHoldings, deleteHolding} {
		post(path, "{}", false, 401, "unauthenticated")
	}
	users.EXPECT().Current(gomock.Any(), "session").Return(session, nil).Times(5)
	price := "1.50"
	details := model.Holding{AssetType: "etf", Symbol: "510300", Currency: "CNY", Quantity: "100", CostPrice: "1.25", CurrentPrice: &price}
	const body = `{"assetType":"etf","symbol":"510300","currency":"CNY","quantity":"100","costPrice":"1.25","currentPrice":"1.50"}`
	trades.EXPECT().SaveHolding(gomock.Any(), int64(7), details).Return(int64(42), nil)
	post(saveHolding, body, true, 200, `"id":"42"`)
	trades.EXPECT().SaveHolding(gomock.Any(), int64(7), details).Return(int64(0), trade.ErrDuplicateHolding)
	post(saveHolding, body, true, 409, "already_exists")
	trades.EXPECT().ListHoldings(gomock.Any(), int64(7)).Return([]*model.Holding{&details}, nil)
	post(listHoldings, "{}", true, 200, `"returnPercent":"20.00"`)
	trades.EXPECT().DeleteHolding(gomock.Any(), int64(7), int64(42)).Return(nil)
	post(deleteHolding, `{"id":"42"}`, true, 200, "{}")
	trades.EXPECT().DeleteHolding(gomock.Any(), int64(7), int64(42)).Return(trade.ErrHoldingNotFound)
	post(deleteHolding, `{"id":"42"}`, true, 404, "not_found")
}
