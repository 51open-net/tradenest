package service

import (
	"fmt"
	"math"
	"math/big"
	"strings"
	"time"

	"github.com/51open-net/tradenest/internal/module/market"
	"github.com/51open-net/tradenest/internal/module/market/model"
)

// KLineAggregator calculates hourly and daily K lines from stored minutes.
type KLineAggregator struct{}

// TradingDay uses the local exchange date, including New York DST transitions.
func (KLineAggregator) TradingDay(row model.MinuteKLine) market.TradingDay {
	zone := model.ExchangeZone("CNY")
	if strings.HasPrefix(row.Symbol, "US.") {
		zone = model.ExchangeZone("USD")
	}
	y, m, d := row.OpenTime.In(zone).Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, zone)
	return market.TradingDay{Symbol: row.Symbol, Start: start.UTC(), End: start.AddDate(0, 0, 1).UTC()}
}

// Aggregate expects one trading day's minutes in ascending time order.
func (KLineAggregator) Aggregate(day market.TradingDay, minutes []model.MinuteKLine) ([]model.HourKLine, model.DayKLine, error) {
	if len(minutes) == 0 {
		return nil, model.DayKLine{}, fmt.Errorf("missing minutes for %s starting at %s", day.Symbol, day.Start)
	}
	var hours []model.HourKLine
	for len(minutes) > 0 {
		start := minutes[0].OpenTime.Truncate(time.Hour)
		next := start.Add(time.Hour)
		n := 1
		for n < len(minutes) && minutes[n].OpenTime.Before(next) {
			n++
		}
		line, err := aggregate(minutes[:n], start)
		if err != nil {
			return nil, model.DayKLine{}, err
		}
		hours = append(hours, model.HourKLine(line))
		minutes = minutes[n:]
	}
	daily, err := aggregate(hours, day.Start)
	if err != nil {
		return nil, model.DayKLine{}, err
	}
	return hours, model.DayKLine(daily), nil
}

// Rows are nonempty and ordered. Unknown extrema stay unknown when a minute
// only has a close price.
func aggregate[T model.MinuteKLine | model.HourKLine](rows []T, start time.Time) (model.MinuteKLine, error) {
	line := model.MinuteKLine(rows[0])
	line.ID = 0
	line.OpenTime = start
	for _, raw := range rows[1:] {
		row := model.MinuteKLine(raw)
		line.Close = row.Close
		if row.Volume > math.MaxInt64-line.Volume {
			return line, fmt.Errorf("volume overflow for %s at %s", line.Symbol, start)
		}
		line.Volume += row.Volume
		if line.Source != row.Source {
			line.Source = "mixed"
		}
		line.High = extreme(line.High, row.High, 1)
		line.Low = extreme(line.Low, row.Low, -1)
	}
	return line, nil
}

func extreme(a, b *string, direction int) *string {
	if a == nil || b == nil {
		return nil
	}
	x, okX := new(big.Rat).SetString(*a)
	y, okY := new(big.Rat).SetString(*b)
	if !okX || !okY {
		return nil
	}
	if x.Cmp(y) == direction {
		return a
	}
	return b
}
