package market

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/51open-net/tradenest/internal/module/market/model"
)

var (
	ErrSymbol      = errors.New("invalid stock symbol")
	ErrUnavailable = errors.New("quotes unavailable")
	ErrRange       = errors.New("invalid minute range")
)

// MinuteResult reports the outcome of a pull for one watched symbol.
type MinuteResult struct {
	Symbol      string
	Source      string
	Count       int
	First, Last time.Time
	Err         error
}

// TradingDay identifies a symbol's half-open trading date in UTC.
type TradingDay struct {
	Symbol     string
	Start, End time.Time
}

// KLineAggregator applies corrections inside the minute write transaction.
type KLineAggregator interface {
	Update(KLineTx, []model.MinuteKLine) error
}

// KLines includes stored lines and provisional lines with ID zero.
type KLines struct {
	Hours []model.HourKLine
	Day   *model.DayKLine
}

//go:generate mockgen -source $GOFILE -destination ./service_mock.go -package $GOPACKAGE

// Service manages user watchlists and synchronizes shared market data.
type Service interface {
	List(ctx context.Context, userID int64) ([]model.Quote, error)
	Follow(ctx context.Context, userID int64, input string) error
	Unfollow(ctx context.Context, userID int64, input string) error
	Refresh(ctx context.Context, userID int64) ([]string, error)
	PullMinutes(ctx context.Context, userID int64, input string, start, end time.Time) ([]MinuteResult, error)
	RunMinuteSync(ctx context.Context, logger *slog.Logger)
	RunKLineSync(ctx context.Context, logger *slog.Logger)
	GetKLines(ctx context.Context, userID int64, symbol, date string) (KLines, error)
}
