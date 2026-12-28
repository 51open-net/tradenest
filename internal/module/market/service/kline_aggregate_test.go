package service

import (
	"testing"
	"time"

	"github.com/51open-net/tradenest/internal/module/market/model"
)

func TestAggregateUSMinutes(t *testing.T) {
	aggregator := KLineAggregator{}
	rows := []model.MinuteKLine{
		{ID: 1, Symbol: "US.AAPL", OpenTime: time.Date(2025, 7, 7, 23, 59, 0, 0, beijing), Close: "120", Volume: 3},
		{ID: 2, Symbol: "US.AAPL", OpenTime: time.Date(2025, 7, 8, 0, 0, 0, 0, beijing), Close: "121", Volume: 4},
	}
	day := aggregator.TradingDay(rows[0])
	if day != aggregator.TradingDay(rows[1]) || day.Start != time.Date(2025, 7, 7, 4, 0, 0, 0, time.UTC) || day.End != day.Start.Add(24*time.Hour) {
		t.Fatalf("unexpected New York day: %+v", day)
	}
	hours, daily, err := aggregator.Aggregate(day, rows)
	if err != nil || len(hours) != 2 || hours[0].ID != 0 || hours[1].ID != 0 || daily.ID != 0 ||
		daily.OpenTime != day.Start || daily.Close != "121" || daily.Volume != 7 {
		t.Fatalf("hours = %+v, daily = %+v, error = %v", hours, daily, err)
	}
}

func TestKLineAggregation(t *testing.T) {
	s, db := testService(t)
	at := time.Date(2025, 1, 6, 9, 58, 0, 0, model.ExchangeZone("CNY"))
	point := func(offset int, open, high, low, close string, volume int64) model.MinuteKLine {
		return model.MinuteKLine{Symbol: "HK.00700", Source: "eastmoney", OpenTime: at.Add(time.Duration(offset) * time.Minute),
			Open: &open, High: &high, Low: &low, Close: close, Volume: volume}
	}
	save := func(rows ...model.MinuteKLine) {
		t.Helper()
		if err := s.minutes.SaveMinutes(t.Context(), rows); err != nil {
			t.Fatal(err)
		}
	}
	save(point(2, "10", "11", "9.9", "11", 7), point(0, "9", "9.9", "8", "9.5", 2), point(1, "9.5", "18", "7", "10", 5))
	var first model.DayKLine
	if err := db.First(&first).Error; err != nil || *first.High != "18" || *first.Low != "7" || first.Volume != 14 {
		t.Fatalf("initial daily K line = %+v, %v", first, err)
	}
	for range 2 {
		save(point(1, "9.5", "10.2", "9", "10", 3))
	}
	var hours []model.HourKLine
	if err := db.Order("open_time").Find(&hours).Error; err != nil || len(hours) != 2 {
		t.Fatalf("hours = %+v, %v", hours, err)
	}
	h := hours[0]
	if h.OpenTime != at.UTC().Truncate(time.Hour) || *h.Open != "9" || *h.High != "10.2" || *h.Low != "8" || h.Close != "10" || h.Volume != 5 || hours[1].Volume != 7 {
		t.Fatalf("incorrect hourly K lines: %+v", hours)
	}
	var days []model.DayKLine
	if err := db.Find(&days).Error; err != nil || len(days) != 1 {
		t.Fatalf("days = %+v, %v", days, err)
	}
	d := days[0]
	if d.OpenTime != time.Date(2025, 1, 5, 16, 0, 0, 0, time.UTC) || *d.Open != "9" || *d.High != "11" || *d.Low != "8" || d.Close != "11" || d.Volume != 12 {
		t.Fatalf("incorrect daily K line: %+v", d)
	}
	save(model.MinuteKLine{Symbol: h.Symbol, Source: "tencent", OpenTime: at.Add(3 * time.Minute), Close: "12", Volume: 1})
	var mixed model.DayKLine
	if err := db.First(&mixed).Error; err != nil || mixed.Source != "mixed" || mixed.High != nil || mixed.Low != nil || mixed.Close != "12" || mixed.Volume != 13 {
		t.Fatalf("mixed daily K line = %+v, %v", mixed, err)
	}
}

func TestKLineAggregationRollback(t *testing.T) {
	s, db := testService(t)
	if err := db.Exec("CREATE TRIGGER reject_day BEFORE INSERT ON market_kline_day BEGIN SELECT RAISE(ABORT, 'rejected'); END").Error; err != nil {
		t.Fatal(err)
	}
	row := model.MinuteKLine{Symbol: "SH.600519", Source: "tencent", OpenTime: time.Date(2025, 1, 6, 10, 0, 0, 0, beijing), Close: "100"}
	if err := s.minutes.SaveMinutes(t.Context(), []model.MinuteKLine{row}); err == nil {
		t.Fatal("expected rejected daily insert")
	}
	for _, table := range []any{&model.MinuteKLine{}, &model.HourKLine{}, &model.DayKLine{}} {
		var count int64
		if err := db.Model(table).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("%T count = %d, %v", table, count, err)
		}
	}
}
