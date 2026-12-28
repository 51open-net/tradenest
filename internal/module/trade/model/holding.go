package model

import (
	"math/big"

	"github.com/51open-net/tradenest/pkg/db"
)

// Holding represents a manually maintained position, independent of trade history.
type Holding struct {
	db.Model
	UserID       int64   `gorm:"type:bigint unsigned;not null;uniqueIndex:uk_holding"`
	AssetType    string  `gorm:"type:varchar(16);not null;uniqueIndex:uk_holding"`
	Symbol       string  `gorm:"type:varchar(64);not null;uniqueIndex:uk_holding"`
	Currency     string  `gorm:"type:char(3);not null;uniqueIndex:uk_holding"`
	Name         string  `gorm:"type:varchar(128);not null"`
	Quantity     string  `gorm:"type:decimal(22,6);not null"`
	CostPrice    string  `gorm:"type:decimal(22,6);not null"`
	CurrentPrice *string `gorm:"type:decimal(22,6)"`
}

func (Holding) TableName() string { return "trade_holdings" }

type HoldingFilter struct {
	ID     db.F[int64]
	UserID db.F[int64]
}

// Valuation rounds only the final amounts. An empty result means unavailable.
func (d Holding) Valuation() (value, profit, percent string) {
	if d.CurrentPrice == nil {
		return
	}
	price, priceOK := new(big.Rat).SetString(*d.CurrentPrice)
	cost, costOK := new(big.Rat).SetString(d.CostPrice)
	quantity, quantityOK := new(big.Rat).SetString(d.Quantity)
	if !priceOK || !costOK || !quantityOK {
		return
	}
	delta := new(big.Rat).Sub(price, cost)
	value = new(big.Rat).Mul(price, quantity).FloatString(2)
	profit = new(big.Rat).Mul(delta, quantity).FloatString(2)
	if cost.Sign() != 0 {
		ratio := new(big.Rat).Quo(delta, cost)
		percent = ratio.Mul(ratio, big.NewRat(100, 1)).FloatString(2)
	}
	return
}
