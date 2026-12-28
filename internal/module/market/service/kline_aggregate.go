package service

import (
	"fmt"
	"maps"
	"math"
	"math/big"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/51open-net/tradenest/internal/module/market"
	"github.com/51open-net/tradenest/internal/module/market/model"
)

// KLineAggregator calculates hourly and daily K lines from stored minutes.
type KLineAggregator struct{ now func() time.Time }

const settlementDelay = 3 * time.Minute

func exchangeZone(symbol string) *time.Location {
	if strings.HasPrefix(symbol, "US.") {
		return model.ExchangeZone("USD")
	}
	return beijing
}

func sessionClose(day market.TradingDay) time.Time {
	hour := 15
	if strings.HasPrefix(day.Symbol, "HK.") || strings.HasPrefix(day.Symbol, "US.") {
		hour = 16
	}
	zone := exchangeZone(day.Symbol)
	y, m, d := day.Start.In(zone).Date()
	return time.Date(y, m, d, hour, 0, 0, 0, zone).UTC()
}

// TradingDay uses the local exchange date, including New York DST transitions.
func (KLineAggregator) TradingDay(row model.MinuteKLine) market.TradingDay {
	zone := exchangeZone(row.Symbol)
	y, m, d := row.OpenTime.In(zone).Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, zone)
	return market.TradingDay{Symbol: row.Symbol, Start: start.UTC(), End: start.AddDate(0, 0, 1).UTC()}
}

// Update only revisits affected hours that have passed the settlement delay.
func (a KLineAggregator) Update(tx market.KLineTx, rows []model.MinuteKLine) error {
	now := time.Now()
	if a.now != nil {
		now = a.now()
	}
	cutoff := now.Add(-settlementDelay)
	groups := make(map[market.TradingDay]map[time.Time]bool)
	for _, row := range rows {
		hour := row.OpenTime.UTC().Truncate(time.Hour)
		day := a.TradingDay(row)
		if hour.Add(time.Hour).After(cutoff) && sessionClose(day).After(cutoff) {
			continue
		}
		if groups[day] == nil {
			groups[day] = make(map[time.Time]bool)
		}
		groups[day][hour] = true
	}
	for day, touched := range groups {
		if err := settleDay(tx, day, touched, !sessionClose(day).After(cutoff), true); err != nil {
			return fmt.Errorf("settle %s at %s: %w", day.Symbol, day.Start, err)
		}
	}
	return nil
}

func settleDay(tx market.KLineTx, day market.TradingDay, touched map[time.Time]bool, closed, correction bool) error {
	existing, err := tx.Hours(day)
	if err != nil {
		return err
	}
	hours := make(map[time.Time]model.HourKLine, len(existing))
	for _, h := range existing {
		h.ID = 0
		hours[h.OpenTime] = h
		if !correction {
			delete(touched, h.OpenTime)
		}
	}
	var stored *model.DayKLine
	if closed {
		stored, err = tx.Day(day)
		if err != nil {
			return err
		}
	}
	if len(touched) == 0 && (!closed || stored != nil) {
		return nil
	}

	var changed []model.HourKLine
	add := func(h model.HourKLine) {
		if old, ok := hours[h.OpenTime]; ok && reflect.DeepEqual(old, h) {
			return
		}
		hours[h.OpenTime] = h
		changed = append(changed, h)
	}
	if closed && stored == nil && correction {
		// The closing print may arrive before the scheduler settles the last hour.
		rows, err := tx.Minutes(day.Symbol, day.Start, day.End)
		if err != nil {
			return err
		}
		lines, err := hourlyLines(rows)
		if err != nil {
			return err
		}
		for _, line := range lines {
			add(line)
		}
	} else {
		for _, hour := range slices.SortedFunc(maps.Keys(touched), time.Time.Compare) {
			rows, err := tx.Minutes(day.Symbol, hour, hour.Add(time.Hour))
			if err != nil {
				return err
			}
			if len(rows) == 0 {
				continue
			}
			line, err := aggregate(rows, hour)
			if err != nil {
				return err
			}
			add(model.HourKLine(line))
		}
	}
	if len(changed) > 0 {
		if err := tx.SaveHours(changed); err != nil {
			return err
		}
	}
	if !closed || len(hours) == 0 || len(changed) == 0 && stored != nil {
		return nil
	}
	ordered := slices.Collect(maps.Values(hours))
	sortHours(ordered)
	line, err := aggregate(ordered, day.Start)
	if err != nil {
		return err
	}
	daily := model.DayKLine(line)
	return tx.SaveDay(&daily)
}

func sortHours(hours []model.HourKLine) {
	slices.SortFunc(hours, func(a, b model.HourKLine) int { return a.OpenTime.Compare(b.OpenTime) })
}

// Aggregate expects one trading day's minutes in ascending time order.
func (KLineAggregator) Aggregate(day market.TradingDay, minutes []model.MinuteKLine) ([]model.HourKLine, model.DayKLine, error) {
	if len(minutes) == 0 {
		return nil, model.DayKLine{}, fmt.Errorf("missing minutes for %s starting at %s", day.Symbol, day.Start)
	}
	hours, err := hourlyLines(minutes)
	if err != nil {
		return nil, model.DayKLine{}, err
	}
	daily, err := aggregate(hours, day.Start)
	if err != nil {
		return nil, model.DayKLine{}, err
	}
	return hours, model.DayKLine(daily), nil
}

func hourlyLines(minutes []model.MinuteKLine) ([]model.HourKLine, error) {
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
			return nil, err
		}
		hours = append(hours, model.HourKLine(line))
		minutes = minutes[n:]
	}
	return hours, nil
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
