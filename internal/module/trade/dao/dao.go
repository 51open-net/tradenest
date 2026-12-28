package dao

import (
	"gorm.io/gorm"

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

// Migrate prepares the trade journal and holdings tables.
func Migrate(conn *gorm.DB) error {
	return conn.AutoMigrate(&model.Trade{}, &model.Holding{})
}
