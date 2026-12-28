package dao

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/51open-net/tradenest/internal/module/market"
	"github.com/51open-net/tradenest/internal/module/market/model"
	"github.com/51open-net/tradenest/pkg/db"
)

type quoteDAO struct {
	*db.BaseDAO[model.Quote, model.QuoteFilter]
	conn *gorm.DB
}

func NewQuoteDao(conn *gorm.DB) market.QuoteDAO {
	return &quoteDAO{BaseDAO: db.NewBaseDAO[model.Quote, model.QuoteFilter](conn), conn: conn}
}

func (d *quoteDAO) SaveQuotes(ctx context.Context, quotes []model.Quote) error {
	return d.CreateInBatches(ctx, quotes, 100, omitID, db.WithClauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "symbol"}, {Name: "open_time"}},
		DoNothing: true,
	}))
}

func omitID(tx *gorm.DB) *gorm.DB { return tx.Omit("ID") }

func (d *quoteDAO) Latest(ctx context.Context, userID int64) ([]model.Quote, error) {
	var rows []model.Quote
	err := d.conn.WithContext(ctx).Raw(`
 SELECT q.* FROM market_watches AS w
 JOIN market_quotes AS q ON q.symbol = w.symbol AND q.open_time = (
    SELECT MAX(h.open_time) FROM market_quotes AS h WHERE h.symbol = w.symbol
 )
 WHERE w.user_id = ? ORDER BY w.created_at DESC, w.symbol`, userID).Scan(&rows).Error
	return rows, err
}
