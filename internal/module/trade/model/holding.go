package model

import (
	"errors"
	"math/big"
	"strings"
	"unicode/utf8"

	"github.com/51open-net/tradenest/pkg/db"
)

// Holding represents a manually maintained position, independent of trade history.
type Holding struct {
	db.Model
	UserID       int64   `gorm:"type:bigint unsigned;not null;uniqueIndex:uk_holding_broker"`
	AssetType    string  `gorm:"type:varchar(16);not null;uniqueIndex:uk_holding_broker"`
	Symbol       string  `gorm:"type:varchar(64);not null;uniqueIndex:uk_holding_broker"`
	Currency     string  `gorm:"type:char(3);not null;uniqueIndex:uk_holding_broker"`
	Broker       string  `gorm:"type:varchar(64);not null;default:'未指定';uniqueIndex:uk_holding_broker"`
	Name         string  `gorm:"type:varchar(128);not null"`
	Quantity     string  `gorm:"type:decimal(22,6);not null"`
	CostPrice    string  `gorm:"type:decimal(22,6);not null"`
	CurrentPrice *string `gorm:"type:decimal(22,6)"`
}

func (Holding) TableName() string { return "trade_holdings" }

// HoldingSymbol returns the position key for a ticker and its ISO currency.
func HoldingSymbol(symbol, currency string) (string, error) {
	var prefix string
	switch currency {
	case "HKD":
		prefix = "HK."
	case "USD":
		prefix = "US."
	}
	code := strings.ToUpper(strings.TrimSpace(symbol))
	if prefix != "" {
		code = strings.TrimSpace(strings.TrimPrefix(code, prefix))
		if strings.HasPrefix(code, "HK.") || strings.HasPrefix(code, "US.") {
			return "", errors.New("市场前缀重复或与币种不符")
		}
	}
	if code == "" || !utf8.ValidString(code) || utf8.RuneCountInString(prefix+code) > 64 {
		return "", errors.New("代码不能为空，含市场前缀最多 64 个字符")
	}
	return prefix + code, nil
}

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
