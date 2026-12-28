package dao

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/51open-net/tradenest/internal/module/trade"
	"github.com/51open-net/tradenest/internal/module/trade/model"
	"github.com/51open-net/tradenest/pkg/db"
)

type tradeDAO struct {
	*db.BaseDAO[model.Trade, model.TradeFilter]
}

func NewTradeDao(conn *gorm.DB) trade.TradeDAO {
	return &tradeDAO{db.NewBaseDAO[model.Trade, model.TradeFilter](conn)}
}

func (d *tradeDAO) Import(ctx context.Context, records []*model.Trade) (int64, error) {
	var imported int64
	err := d.Transaction(ctx, func(tx *gorm.DB) error {
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(records, 200)
		imported = result.RowsAffected
		return result.Error
	})
	if err != nil {
		return 0, err
	}
	return imported, nil
}

// Migrate prepares the trade journal and holdings tables.
func Migrate(conn *gorm.DB) error {
	return conn.AutoMigrate(&model.Trade{}, &model.Holding{})
}
