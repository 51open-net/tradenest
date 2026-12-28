package service

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/51open-net/tradenest/internal/module/market"
	"github.com/51open-net/tradenest/internal/module/market/model"
)

// RunKLineSync works independently of network polling, including lunch breaks
// and days when a user only imports minutes manually.
func (s *Service) RunKLineSync(ctx context.Context, logger *slog.Logger) {
	var last time.Time
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for ctx.Err() == nil {
		now := time.Now()
		boundary := now.Add(-settlementDelay).UTC().Truncate(time.Hour)
		if boundary.After(last) {
			if err := s.settleKLines(ctx, last, now); err == nil {
				last = boundary
			} else if ctx.Err() == nil {
				logger.Error("settle K lines", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) settleKLines(ctx context.Context, last, now time.Time) error {
	symbols, err := s.minutes.MinuteSymbols(ctx)
	if err != nil {
		return err
	}
	a := KLineAggregator{}
	for _, symbol := range symbols {
		since := last
		// At close include stocks with no trades in the final hour.
		if !last.IsZero() {
			day := a.TradingDay(model.MinuteKLine{Symbol: symbol, OpenTime: last})
			closeAt := sessionClose(day)
			if last.Before(closeAt) && !now.Add(-settlementDelay).Before(closeAt) {
				since = day.Start
			}
		}
		keys, err := s.minutes.MinuteHours(ctx, symbol, since)
		if err != nil {
			return err
		}
		for len(keys) > 0 {
			day := a.TradingDay(model.MinuteKLine{Symbol: symbol, OpenTime: keys[0]})
			touched := make(map[time.Time]bool)
			closed := !sessionClose(day).After(now.Add(-settlementDelay))
			for len(keys) > 0 && keys[0].Before(day.End) {
				if closed || !keys[0].Add(time.Hour+settlementDelay).After(now) {
					touched[keys[0]] = true
				}
				keys = keys[1:]
			}
			if len(touched) == 0 {
				continue
			}
			if err := s.minutes.WithKLines(ctx, true, func(tx market.KLineTx) error {
				return settleDay(tx, day, touched, closed, false)
			}); err != nil {
				return fmt.Errorf("settle %s on %s: %w", symbol, day.Start, err)
			}
		}
	}
	return nil
}

// GetKLines returns one exchange-local date from the caller's watchlist.
func (s *Service) GetKLines(ctx context.Context, userID int64, input, date string) (market.KLines, error) {
	var result market.KLines
	symbol, err := normalize(input)
	if err != nil {
		return result, market.ErrSymbol
	}
	symbols, err := s.watches.Symbols(ctx, userID)
	if err != nil {
		return result, fmt.Errorf("list watched symbols: %w", err)
	}
	if !slices.Contains(symbols, symbol) {
		return result, market.ErrSymbol
	}
	now := time.Now()
	at := now
	if date != "" {
		at, err = time.ParseInLocation(time.DateOnly, date, exchangeZone(symbol))
		if err != nil || at.After(now) || at.Year() < 1000 {
			return result, market.ErrRange
		}
	}
	day := KLineAggregator{}.TradingDay(model.MinuteKLine{Symbol: symbol, OpenTime: at})
	err = s.minutes.WithKLines(ctx, false, func(tx market.KLineTx) error {
		var err error
		result, err = readKLines(tx, day, now)
		return err
	})
	return result, err
}

func readKLines(tx market.KLineTx, day market.TradingDay, now time.Time) (market.KLines, error) {
	var result market.KLines
	hours, err := tx.Hours(day)
	if err != nil {
		return result, err
	}
	daily, err := tx.Day(day)
	if err != nil {
		return result, err
	}
	if daily != nil {
		return market.KLines{Hours: hours, Day: daily}, nil
	}
	start := day.Start
	if len(hours) > 0 {
		start = hours[len(hours)-1].OpenTime.Add(time.Hour)
	}
	end := now.UTC().Truncate(time.Minute).Add(time.Minute)
	if end.After(day.End) {
		end = day.End
	}
	if start.Before(end) {
		minutes, err := tx.Minutes(day.Symbol, start, end)
		if err != nil {
			return result, err
		}
		if len(minutes) > 0 {
			pending, err := hourlyLines(minutes)
			if err != nil {
				return result, err
			}
			hours = append(hours, pending...)
		}
	}
	if len(hours) == 0 {
		return result, nil
	}
	line, err := aggregate(hours, day.Start)
	if err != nil {
		return result, err
	}
	provisional := model.DayKLine(line)
	return market.KLines{Hours: hours, Day: &provisional}, nil
}
