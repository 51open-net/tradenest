package dao_test

import (
	"slices"
	"testing"
	"time"

	"github.com/51open-net/tradenest/internal/module/market/dao"
	"github.com/51open-net/tradenest/internal/module/market/model"
	"github.com/51open-net/tradenest/internal/module/market/service"
)

func TestMarketKeysAndUpserts(t *testing.T) {
	db := testMarketDB(t)
	tables := []string{"market_quotes", "market_kline_minute", "market_kline_hour", "market_kline_day"}
	ctx := t.Context()
	at := time.Date(2025, 1, 6, 9, 30, 0, 0, model.ExchangeZone("CNY"))
	quotes := dao.NewQuoteDao(db)
	minutes := dao.NewMinuteKLineDao(db, service.KLineAggregator{})
	save := func(volume int64) {
		t.Helper()
		q := model.Quote{Symbol: "HK.00700", OpenTime: at, Name: "Tencent", Currency: "HKD", Price: "350", PreviousClose: "349",
			Open: "348", High: "352", Low: "347", ChangePercent: "0.5", Volume: volume}
		if err := quotes.SaveQuotes(ctx, []model.Quote{q}); err != nil {
			t.Fatal(err)
		}
		minute := model.MinuteKLine{Symbol: q.Symbol, OpenTime: at, Source: "tencent", Close: "350", Volume: volume}
		if err := minutes.SaveMinutes(ctx, []model.MinuteKLine{minute}); err != nil {
			t.Fatal(err)
		}
	}
	ids := make(map[string]int64)
	checkRows := func(volume int64) {
		t.Helper()
		for _, table := range tables {
			var rows []struct{ ID, Volume int64 }
			if err := db.Table(table).Select("id, volume").Find(&rows).Error; err != nil || len(rows) != 1 || rows[0].ID <= 0 {
				t.Fatalf("%s rows = %+v, %v", table, rows, err)
			}
			if old := ids[table]; old != 0 && rows[0].ID != old {
				t.Fatalf("%s ID changed from %d to %d", table, old, rows[0].ID)
			}
			ids[table] = rows[0].ID
			want := volume
			if table == "market_quotes" {
				want = 123
			}
			if rows[0].Volume != want {
				t.Fatalf("%s volume = %d, want %d", table, rows[0].Volume, want)
			}
		}
	}
	save(123)
	checkRows(123)
	if err := dao.Migrate(db); err != nil {
		t.Fatal(err)
	}
	checkRows(123)
	for _, table := range tables {
		var pk, unique []string
		if err := db.Raw("SELECT name FROM pragma_table_info(?) WHERE pk > 0", table).Scan(&pk).Error; err != nil || !slices.Equal(pk, []string{"id"}) {
			t.Fatalf("%s primary key = %v, %v", table, pk, err)
		}
		err := db.Raw(`SELECT col.name FROM pragma_index_list(?) idx JOIN pragma_index_info(idx.name) col
			WHERE idx."unique" = 1 ORDER BY col.seqno`, table).Scan(&unique).Error
		if err != nil || !slices.Equal(unique, []string{"symbol", "open_time"}) {
			t.Fatalf("%s unique key = %v, %v", table, unique, err)
		}
	}
	save(456)
	checkRows(456)
}
