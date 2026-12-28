package service

import (
	"errors"
	"testing"
	"time"

	"github.com/51open-net/tradenest/internal/module/market"
	"github.com/51open-net/tradenest/internal/module/market/dao"
	"github.com/51open-net/tradenest/internal/module/market/model"
)

func TestKLineSettlementAndRead(t *testing.T) {
	ctx := t.Context()
	s, conn := testService(t)
	const symbol = "SH.600519"
	if err := conn.Create(&model.Watch{UserID: 7, Symbol: symbol}).Error; err != nil {
		t.Fatal(err)
	}
	at := func(hour, minute int) time.Time { return time.Date(2025, 1, 6, hour, minute, 0, 0, beijing) }
	now := at(9, 59)
	s.minutes = dao.NewMinuteKLineDao(conn, KLineAggregator{now: func() time.Time { return now }})
	save := func(open time.Time, volume int64) {
		t.Helper()
		if err := s.minutes.SaveMinutes(ctx, []model.MinuteKLine{{Symbol: symbol, OpenTime: open, Volume: volume, Source: "tencent", Close: "10"}}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(storedHours, storedDays int64, count int, volume int64) {
		t.Helper()
		got, err := s.GetKLines(ctx, 7, symbol, "2025-01-06")
		if err != nil || len(got.Hours) != count || got.Day == nil || got.Day.Volume != volume || (got.Day.ID != 0) != (storedDays == 1) {
			t.Fatalf("%v: hours=%+v day=%+v err=%v", now, got.Hours, got.Day, err)
		}
		for i, h := range got.Hours {
			if (h.ID != 0) != (int64(i) < storedHours) {
				t.Fatalf("hour %d: %+v", i, h)
			}
		}
		for table, want := range map[string]int64{"market_kline_hour": storedHours, "market_kline_day": storedDays} {
			var n int64
			if err := conn.Table(table).Count(&n).Error; err != nil || n != want {
				t.Fatalf("%s count = %d, want %d, %v", table, n, want, err)
			}
		}
	}
	settle := func(last time.Time) {
		t.Helper()
		if err := s.settleKLines(ctx, last, now); err != nil {
			t.Fatal(err)
		}
	}
	save(now, 2)
	check(0, 0, 1, 2)
	now = at(10, 2)
	save(now, 5)
	settle(time.Time{})
	check(0, 0, 2, 7)
	now = at(10, 3)
	settle(at(9, 0))
	check(1, 0, 2, 7)
	now = at(10, 35)
	save(now, 7)
	save(at(9, 59), 4)
	check(1, 0, 2, 16)
	now = at(12, 3)
	settle(at(10, 0))
	check(2, 0, 2, 16)
	now = at(15, 2)
	settle(at(12, 0))
	check(2, 0, 2, 16)
	now = at(15, 3)
	settle(at(14, 0))
	check(2, 1, 2, 16)
	save(at(10, 35), 9)
	check(2, 1, 2, 18)
	// Existing aggregates must not be rewritten by duplicate pulls or restarts.
	for _, table := range []string{"market_kline_hour", "market_kline_day"} {
		if err := conn.Exec("CREATE TRIGGER reject_" + table + " BEFORE INSERT ON " + table + " BEGIN SELECT RAISE(ABORT,'duplicate'); END").Error; err != nil {
			t.Fatal(err)
		}
	}
	save(at(10, 35), 9)
	settle(time.Time{})
	check(2, 1, 2, 18)
	if _, err := s.GetKLines(ctx, 8, symbol, "2025-01-06"); !errors.Is(err, market.ErrSymbol) {
		t.Fatal(err)
	}
	if _, err := s.GetKLines(ctx, 7, symbol, "2025-02-31"); !errors.Is(err, market.ErrRange) {
		t.Fatal(err)
	}
}

func TestKLineRestartAndClose(t *testing.T) {
	ctx := t.Context()
	s, conn := testService(t)
	const symbol = "US.AAPL"
	ny := model.ExchangeZone("USD")
	var rows []model.MinuteKLine
	for _, month := range []time.Month{time.January, time.July} {
		for _, hour := range []int{9, 15} {
			rows = append(rows, model.MinuteKLine{Symbol: symbol, OpenTime: time.Date(2025, month, 6, hour, 30, 0, 0, ny), Source: "tencent", Close: "120", Volume: 3})
		}
	}
	if err := conn.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Date(2025, 7, 6, 16, 2, 0, 0, ny)
	if err := s.settleKLines(ctx, time.Time{}, now); err != nil {
		t.Fatal(err)
	}
	var days []model.DayKLine
	if err := conn.Find(&days).Error; err != nil || len(days) != 1 || days[0].Volume != 6 || days[0].OpenTime.Hour() != 5 {
		t.Fatalf("winter day: %+v %v", days, err)
	}
	now = now.Add(time.Minute)
	// The closing print reaches the database before the last hour's scheduled run.
	s.minutes = dao.NewMinuteKLineDao(conn, KLineAggregator{now: func() time.Time { return now }})
	if err := s.minutes.SaveMinutes(ctx, []model.MinuteKLine{{Symbol: symbol, OpenTime: now.Add(-3 * time.Minute), Source: "tencent", Close: "122", Volume: 2}}); err != nil {
		t.Fatal(err)
	}
	if err := conn.Order("open_time").Find(&days).Error; err != nil || len(days) != 2 || days[1].OpenTime.Hour() != 4 || days[1].Volume != 8 || days[1].Close != "122" {
		t.Fatalf("summer day: %+v %v", days, err)
	}
}
