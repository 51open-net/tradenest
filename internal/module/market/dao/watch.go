package dao

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/51open-net/tradenest/internal/module/market"
	"github.com/51open-net/tradenest/internal/module/market/model"
	"github.com/51open-net/tradenest/pkg/db"
)

type watchDAO struct {
	*db.BaseDAO[model.Watch, model.WatchFilter]
}

func NewWatchDao(conn *gorm.DB) market.WatchDAO {
	return &watchDAO{BaseDAO: db.NewBaseDAO[model.Watch, model.WatchFilter](conn)}
}

// Follow commits the watch and its first quote together.
func (d *watchDAO) Follow(ctx context.Context, userID int64, q model.Quote) error {
	return d.Transaction(ctx, func(tx *gorm.DB) error {
		watch := model.Watch{UserID: userID, Symbol: q.Symbol}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&watch).Error; err != nil {
			return err
		}
		return NewQuoteDao(tx).SaveQuotes(ctx, []model.Quote{q})
	})
}

func (d *watchDAO) Symbols(ctx context.Context, userID int64) ([]string, error) {
	return d.symbols(ctx, &model.WatchFilter{UserID: db.Eq(userID)})
}

func (d *watchDAO) AllSymbols(ctx context.Context) ([]string, error) {
	return d.symbols(ctx, nil, db.WithGroup("symbol"))
}

func (d *watchDAO) symbols(ctx context.Context, filter *model.WatchFilter, opts ...db.Option) ([]string, error) {
	rows, err := d.Find(ctx, filter, append(opts, db.WithField("symbol"), db.WithOrder("symbol", nil))...)
	if err != nil {
		return nil, err
	}
	symbols := make([]string, len(rows))
	for i, row := range rows {
		symbols[i] = row.Symbol
	}
	return symbols, nil
}
