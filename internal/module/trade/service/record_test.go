//go:build cgo

package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/samber/do/v2"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/51open-net/tradenest/internal/module/trade"
	"github.com/51open-net/tradenest/internal/module/trade/model"
)

func recordService(t *testing.T) (trade.Service, *gorm.DB) {
	t.Helper()
	conn, err := gorm.Open(sqlite.Open(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := conn.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { sqlDB.Close() })
	// SQLite needs INTEGER PRIMARY KEY and DATETIME in place of the MySQL types.
	const schema = `
	CREATE TABLE trade_records (
		id INTEGER PRIMARY KEY, created_at DATETIME, updated_at DATETIME, user_id INTEGER,
		import_key TEXT, source TEXT, market TEXT, time_zone TEXT, asset_type TEXT, name TEXT, broker TEXT,
		currency TEXT, symbol TEXT, action TEXT, price TEXT, quantity INTEGER, strategy TEXT,
		note TEXT, traded_at DATETIME, UNIQUE(user_id, import_key)
	);
	CREATE TABLE trade_holdings (
		id INTEGER PRIMARY KEY, created_at DATETIME, updated_at DATETIME, user_id INTEGER,
		asset_type TEXT, symbol TEXT, currency TEXT, name TEXT, quantity TEXT, cost_price TEXT,
		current_price TEXT, broker TEXT, UNIQUE(user_id, asset_type, symbol, currency, broker)
	);`
	if err := conn.Exec(schema).Error; err != nil {
		t.Fatal(err)
	}
	i := do.New()
	t.Cleanup(func() { i.Shutdown() })
	do.ProvideValue(i, conn)
	s, err := New(i)
	if err != nil {
		t.Fatal(err)
	}
	return s, conn
}

func TestBrokerBalances(t *testing.T) {
	s, _ := recordService(t)
	ctx := t.Context()
	d := sampleDetails()
	for _, name := range []string{" 东方财富 ", "支付宝"} {
		d.Broker = name
		if _, err := s.Create(ctx, 7, d); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Create(ctx, 8, d); err != nil {
		t.Fatal(err)
	}
	d.Action = model.ActionSell
	d.Quantity = 101
	if _, err := s.Create(ctx, 7, d); !errors.Is(err, trade.ErrInvalidTrade) {
		t.Fatalf("cross-broker oversell: %v", err)
	}
	d.Quantity = 100
	if _, err := s.Create(ctx, 7, d); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ListHoldings(ctx, 7)
	if err != nil || len(rows) != 1 || rows[0].Broker != "东方财富" || rows[0].Quantity != "100.000000" {
		t.Fatalf("remaining holdings = %+v, %v", rows, err)
	}
	list, err := s.List(ctx, 7, trade.ListOptions{Broker: "支付宝"})
	if err != nil || list.Total != 2 || len(list.Records) != 2 || list.Records[0].Broker != "支付宝" {
		t.Fatalf("filtered trades = %+v, %v", list, err)
	}
	brokers, err := s.ListBrokers(ctx, 7)
	if err != nil || len(brokers) != 2 || brokers[0] != (model.Broker{Name: "东方财富", Holdings: 1, Trades: 1}) || brokers[1] != (model.Broker{Name: "支付宝", Trades: 2}) {
		t.Fatalf("broker summary = %+v, %v", brokers, err)
	}
}

func TestHoldingSymbolMatching(t *testing.T) {
	s, _ := recordService(t)
	ctx := t.Context()
	for _, tc := range []struct{ currency, bare, want string }{
		{"CNY", "600519", "600519"},
		{"HKD", "00700", "HK.00700"},
		{"USD", "aapl", "US.AAPL"},
	} {
		h := model.Holding{AssetType: "stock", Symbol: tc.bare, Currency: tc.currency, Quantity: "100", CostPrice: "10"}
		id, err := s.SaveHolding(ctx, 7, h)
		if err != nil {
			t.Fatal(err)
		}
		d := sampleDetails()
		d.Currency, d.Quantity, d.Action = tc.currency, 25, model.ActionSell
		for _, symbol := range []string{tc.bare, strings.ToLower(tc.want)} {
			d.Symbol = symbol
			if _, err := s.Create(ctx, 7, d); err != nil {
				t.Fatal(err)
			}
		}
		rows, err := s.ListHoldings(ctx, 7)
		if err != nil || len(rows) != 1 || rows[0].ID != id || rows[0].Symbol != tc.want || rows[0].Quantity != "50.000000" {
			t.Fatalf("%s: holdings = %+v, %v", tc.want, rows, err)
		}
		if err := s.DeleteHolding(ctx, 7, id); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTradeBalances(t *testing.T) {
	s, conn := recordService(t)
	ctx := t.Context()
	d := sampleDetails()
	d.AssetType = "etf"
	d.Currency = "hkd"
	for _, tc := range []struct {
		action            model.Action
		price             string
		qty               int64
		wantQty, wantCost string
	}{
		{model.ActionBuy, "10", 100, "100.000000", "10.000000"},
		{model.ActionAdd, "13", 50, "150.000000", "11.000000"},
		{model.ActionReduce, "20", 25, "125.000000", "11.000000"},
		{model.ActionSell, "12", 125, "", ""},
	} {
		d.Action, d.Price, d.Quantity = tc.action, tc.price, tc.qty
		r, err := s.Create(ctx, 7, d)
		if err != nil || r.ID == 0 || r.Symbol != "600519" || r.UserID != 7 {
			t.Fatalf("create %s: %+v, %v", tc.action, r, err)
		}
		rows, err := s.ListHoldings(ctx, 7)
		if err != nil {
			t.Fatal(err)
		}
		if tc.wantQty == "" {
			if len(rows) != 0 {
				t.Fatal("position still open")
			}
		} else if len(rows) != 1 || rows[0].Quantity != tc.wantQty || rows[0].CostPrice != tc.wantCost || rows[0].AssetType != "etf" || rows[0].Currency != "HKD" {
			t.Fatalf("wrong balance after %s: %v", tc.action, rows)
		}
		if tc.action == model.ActionBuy {
			d.Action = model.ActionSell
			if _, err := s.Create(ctx, 8, d); !errors.Is(err, trade.ErrInvalidTrade) {
				t.Fatalf("cross-user sale: %v", err)
			}
		}
	}
	if err := conn.Exec("CREATE TRIGGER reject_trade BEFORE INSERT ON trade_records BEGIN SELECT RAISE(ABORT, 'rejected'); END").Error; err != nil {
		t.Fatal(err)
	}
	d.Action = model.ActionBuy
	if _, err := s.Create(ctx, 7, d); err == nil {
		t.Fatal("expected insert to fail")
	}
	if rows, err := s.ListHoldings(ctx, 7); err != nil || len(rows) != 0 {
		t.Fatalf("balance not rolled back: %v %v", rows, err)
	}
}

func TestImportBalances(t *testing.T) {
	s, conn := recordService(t)
	ctx := t.Context()
	sell := strings.NewReplacer("买入", "卖出", "13:30", "14:30", "1,000", "400").Replace(hkRow)
	file := []byte(futuHeader + sell + hkRow)
	for _, want := range []int{2, 0} {
		result, err := s.Import(ctx, 7, "futu", file, true)
		if err != nil || result.Imported != want {
			t.Fatalf("import: %+v %v", result, err)
		}
	}
	oversell := strings.NewReplacer("400", "601", "14:30", "15:00").Replace(sell)
	if _, err := s.Import(ctx, 7, "futu", []byte(futuHeader+oversell), true); !errors.Is(err, trade.ErrInvalidTrade) {
		t.Fatalf("oversell: %v", err)
	}
	rows, err := s.ListHoldings(ctx, 7)
	if err != nil || len(rows) != 1 || rows[0].Quantity != "600.000000" || rows[0].Currency != "HKD" || rows[0].Symbol != "HK.00123" {
		t.Fatalf("unexpected holdings %v, %v", rows, err)
	}
	var count int64
	if err := conn.Model(&model.Trade{}).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("records: %d, %v", count, err)
	}
}
