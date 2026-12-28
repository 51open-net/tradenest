package model

import (
	"time"

	"github.com/51open-net/tradenest/pkg/db"
)

type Action string

const (
	FutuBroker        = "富途牛牛"
	UnspecifiedBroker = "未指定"
)

type Broker struct {
	Name     string
	Holdings int64
	Trades   int64
}

const (
	ActionBuy    Action = "buy"
	ActionSell   Action = "sell"
	ActionAdd    Action = "add"
	ActionReduce Action = "reduce"
)

type Trade struct {
	db.Model
	UserID    int64   `gorm:"type:bigint unsigned;not null;index:idx_trade_user_time,priority:1;uniqueIndex:uk_trade_import"`
	ImportKey *string `gorm:"type:char(64);uniqueIndex:uk_trade_import"`
	Source    string  `gorm:"type:varchar(16);not null;default:''"`
	Market    string  `gorm:"type:varchar(32);not null;default:''"`
	TimeZone  string  `gorm:"type:varchar(32);not null;default:''"`
	Details
}

func (Trade) TableName() string { return "trade_records" }

// Details contains only the fields editable by the owner of a trade.
type Details struct {
	Broker    string    `gorm:"type:varchar(64);not null;default:'未指定'"`
	AssetType string    `gorm:"type:varchar(16);not null;default:''"`
	Name      string    `gorm:"type:varchar(128);not null;default:''"`
	Currency  string    `gorm:"type:varchar(16);not null;default:''"`
	Symbol    string    `gorm:"type:varchar(64);not null"`
	Action    Action    `gorm:"type:varchar(16);not null"`
	Price     string    `gorm:"type:decimal(20,4);not null"`
	Quantity  int64     `gorm:"type:bigint unsigned;not null"`
	Strategy  string    `gorm:"type:varchar(128);not null"`
	Note      string    `gorm:"type:text;not null"`
	TradedAt  time.Time `gorm:"type:datetime(3);not null;index:idx_trade_user_time,priority:2"`
}

type TradeFilter struct {
	ID     db.F[int64]
	UserID db.F[int64]
	Symbol db.F[string]
	Action db.F[Action]
	Broker db.F[string]
}
