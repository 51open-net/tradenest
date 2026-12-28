package service

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/51open-net/tradenest/internal/module/market"
	"github.com/51open-net/tradenest/internal/module/market/model"
)

// PullMinutes only accepts stocks on the caller's watchlist.
func (s *Service) PullMinutes(ctx context.Context, userID int64, input string, start, end time.Time) ([]market.MinuteResult, error) {
	if start.IsZero() || start.After(end) || end.After(time.Now()) || !start.Equal(start.Truncate(time.Minute)) || !end.Equal(end.Truncate(time.Minute)) {
		return nil, market.ErrRange
	}
	symbols, err := s.watches.Symbols(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list watched symbols: %w", err)
	}
	if input != "" {
		symbol, err := normalize(input)
		if err != nil || !slices.Contains(symbols, symbol) {
			return nil, market.ErrSymbol
		}
		symbols = []string{symbol}
	}
	var results []market.MinuteResult
	for _, symbol := range symbols {
		result := s.syncMinutes(ctx, symbol, start, end, 5)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	return results, nil
}

func (s *Service) syncMinutes(ctx context.Context, symbol string, start, end time.Time, days int) market.MinuteResult {
	result := market.MinuteResult{Symbol: symbol, Source: "eastmoney"}
	lines, err := s.fetchMinutes(ctx, symbol, days)
	var rows []model.MinuteKLine
	if err == nil {
		rows, err = parseMinutes(symbol, lines, start, end)
	}
	if err != nil && ctx.Err() == nil {
		result.Source = "tencent"
		rows, err = s.tencentMinutes(ctx, symbol, start, end, days)
	}
	if err != nil || len(rows) == 0 {
		result.Err = err
		return result
	}
	if err := s.minutes.SaveMinutes(ctx, rows); err != nil {
		result.Err = fmt.Errorf("save minute data: %w", err)
		return result
	}
	result.Count = len(rows)
	result.First = rows[0].OpenTime.In(beijing)
	result.Last = rows[len(rows)-1].OpenTime.In(beijing)
	return result
}

// RunMinuteSync serializes ticks and stops before the database is closed.
func (s *Service) RunMinuteSync(ctx context.Context, logger *slog.Logger) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.syncWatched(ctx, logger, time.Now())
		}
	}
}

func (s *Service) syncWatched(ctx context.Context, logger *slog.Logger, now time.Time) {
	symbols, err := s.watches.AllSymbols(ctx)
	if err != nil {
		logger.Error("list stocks for minute sync", "error", err)
		return
	}
	for _, symbol := range symbols {
		if ctx.Err() != nil {
			return
		}
		if !sessionActive(symbol, now) {
			continue
		}
		// Fetch the full current session to recover from downtime, and recheck
		// the last stored minute because its price may still have been moving.
		start := now.Add(-10 * time.Hour)
		last, err := s.minutes.LastMinute(ctx, symbol)
		if err != nil {
			logger.Error("read last minute", "symbol", symbol, "error", err)
			continue
		}
		if last.After(start) {
			start = last
		}
		result := s.syncMinutes(ctx, symbol, start, now, 1)
		if result.Err != nil && ctx.Err() == nil {
			logger.Warn("minute sync failed", "symbol", symbol, "error", result.Err)
		}
	}
}

func sessionActive(symbol string, now time.Time) bool {
	local := now.In(beijing)
	usStock := strings.HasPrefix(symbol, "US.")
	if usStock {
		local = now.In(model.ExchangeZone("USD"))
	}
	if local.Weekday() == time.Saturday || local.Weekday() == time.Sunday {
		return false
	}
	hm := local.Hour()*100 + local.Minute()
	if hm < 930 {
		return false
	}
	if usStock {
		return hm <= 1630
	}
	if strings.HasPrefix(symbol, "HK.") {
		return hm <= 1230 || hm >= 1300 && hm <= 1630
	}
	return hm <= 1200 || hm >= 1300 && hm <= 1530
}
