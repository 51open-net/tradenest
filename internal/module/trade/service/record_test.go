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
		import_key TEXT, source TEXT, market TEXT, time_zone TEXT, asset_type TEXT, name TEXT,
		currency TEXT, symbol TEXT, action TEXT, price TEXT, quantity INTEGER, strategy TEXT,
		note TEXT, traded_at DATETIME, UNIQUE(user_id, import_key)
	);
	CREATE TABLE trade_holdings (
		id INTEGER PRIMARY KEY, created_at DATETIME, updated_at DATETIME, user_id INTEGER,
		asset_type TEXT, symbol TEXT, currency TEXT, name TEXT, quantity TEXT, cost_price TEXT,
		current_price TEXT, UNIQUE(user_id, asset_type, symbol, currency)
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
	if err != nil || len(rows) != 1 || rows[0].Quantity != "600.000000" || rows[0].Currency != "HKD" {
		t.Fatalf("unexpected holdings %v, %v", rows, err)
	}
	var count int64
	if err := conn.Model(&model.Trade{}).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("records: %d, %v", count, err)
	}
}
