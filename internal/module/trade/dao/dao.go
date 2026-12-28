package dao

import (
	"context"

	"gorm.io/gorm"

	"github.com/51open-net/tradenest/internal/module/trade"
	"github.com/51open-net/tradenest/internal/module/trade/model"
	"github.com/51open-net/tradenest/pkg/db"
)

type tradeDAO struct {
	*db.BaseDAO[model.Trade, model.TradeFilter]
	conn *gorm.DB
}

func NewTradeDao(conn *gorm.DB) trade.TradeDAO {
	return &tradeDAO{db.NewBaseDAO[model.Trade, model.TradeFilter](conn), conn}
}

// Migrate prepares the trade journal and holdings tables.
func Migrate(conn *gorm.DB) error {
	return conn.AutoMigrate(&model.Trade{}, &model.Holding{})
}

func (d *tradeDAO) ListBrokers(ctx context.Context, userID int64) ([]model.Broker, error) {
	var rows []model.Broker
	err := d.conn.WithContext(ctx).Raw(`
		SELECT broker AS name, SUM(holdings) AS holdings, SUM(trades) AS trades FROM (
			SELECT broker, COUNT(*) AS holdings, 0 AS trades FROM trade_holdings WHERE user_id = ? GROUP BY broker
			UNION ALL
			SELECT broker, 0 AS holdings, COUNT(*) AS trades FROM trade_records WHERE user_id = ? GROUP BY broker
		) AS counts GROUP BY broker ORDER BY broker`, userID, userID).Scan(&rows).Error
	return rows, err
}
