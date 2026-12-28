package market

import (
	"context"
	"time"

	"github.com/51open-net/tradenest/internal/module/market/model"
	"github.com/51open-net/tradenest/pkg/db"
)

//go:generate mockgen -source $GOFILE -destination ./dao_mock.go -package $GOPACKAGE

type WatchDAO interface {
	Follow(ctx context.Context, userID int64, q model.Quote) error
	Delete(context.Context, *model.WatchFilter) (int64, error)
	Symbols(ctx context.Context, userID int64) ([]string, error)
	AllSymbols(ctx context.Context) ([]string, error)
}

type QuoteDAO interface {
	Latest(ctx context.Context, userID int64) ([]model.Quote, error)
	SaveQuotes(ctx context.Context, quotes []model.Quote) error
}

type MinuteKLineDAO interface {
	LastMinute(ctx context.Context, symbol string) (time.Time, error)
	SaveMinutes(ctx context.Context, rows []model.MinuteKLine) error
}

type HourKLineDAO interface {
	CreateInBatches(context.Context, []model.HourKLine, int, ...db.Option) error
}

type DayKLineDAO interface {
	Create(context.Context, *model.DayKLine, ...db.Option) error
}
