package service

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/samber/do/v2"
	"gorm.io/gorm"

	"github.com/51open-net/tradenest/internal/module/market"
	"github.com/51open-net/tradenest/internal/module/market/dao"
	"github.com/51open-net/tradenest/internal/module/market/model"
	"github.com/51open-net/tradenest/pkg/db"
)

type Service struct {
	watches market.WatchDAO
	quotes  market.QuoteDAO
	minutes market.MinuteKLineDAO
	client  *http.Client
}

var _ market.Service = (*Service)(nil)

func New(i do.Injector) (market.Service, error) {
	conn, err := do.Invoke[*gorm.DB](i)
	if err != nil {
		return nil, fmt.Errorf("get market database: %w", err)
	}
	return &Service{
		watches: dao.NewWatchDao(conn),
		quotes:  dao.NewQuoteDao(conn),
		minutes: dao.NewMinuteKLineDao(conn, KLineAggregator{}),
		client:  &http.Client{Timeout: 8 * time.Second},
	}, nil
}

func (s *Service) List(ctx context.Context, userID int64) ([]model.Quote, error) {
	return s.quotes.Latest(ctx, userID)
}

func (s *Service) Follow(ctx context.Context, userID int64, input string) error {
	symbol, err := normalize(input)
	if err != nil {
		return err
	}
	quotes, err := s.fetch(ctx, []string{symbol})
	if err != nil {
		return fmt.Errorf("%w: %w", market.ErrUnavailable, err)
	}
	q, ok := quotes[symbol]
	if !ok {
		return market.ErrUnavailable
	}
	return s.watches.Follow(ctx, userID, q)
}

func (s *Service) Unfollow(ctx context.Context, userID int64, input string) error {
	symbol, err := normalize(input)
	if err != nil {
		return err
	}
	_, err = s.watches.Delete(ctx, &model.WatchFilter{UserID: db.Eq(userID), Symbol: db.Eq(symbol)})
	return err
}

// Refresh keeps the last known price for missing or invalid quotes.
func (s *Service) Refresh(ctx context.Context, userID int64) ([]string, error) {
	symbols, err := s.watches.Symbols(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list watched symbols: %w", err)
	}
	var failed []string
	for batch := range slices.Chunk(symbols, 50) {
		quotes, err := s.fetch(ctx, batch)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			failed = append(failed, batch...)
			continue
		}
		var rows []model.Quote
		for _, symbol := range batch {
			if q, ok := quotes[symbol]; ok {
				rows = append(rows, q)
			} else {
				failed = append(failed, symbol)
			}
		}
		if len(rows) > 0 {
			if err := s.quotes.SaveQuotes(ctx, rows); err != nil {
				return nil, fmt.Errorf("save quotes: %w", err)
			}
		}
	}
	return failed, nil
}
