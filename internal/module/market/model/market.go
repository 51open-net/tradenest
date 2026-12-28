package model

import (
	"time"
	_ "time/tzdata"

	"github.com/51open-net/tradenest/pkg/db"
)

var (
	china      = time.FixedZone("CST", 8*3600)
	newYork, _ = time.LoadLocation("America/New_York")
)

func ExchangeZone(currency string) *time.Location {
	if currency == "USD" {
		return newYork
	}
	return china
}

type Watch struct {
	UserID    int64  `gorm:"primaryKey;autoIncrement:false"`
	Symbol    string `gorm:"primaryKey;size:16"`
	CreatedAt time.Time
}

func (Watch) TableName() string { return "market_watches" }

type WatchFilter struct {
	UserID db.F[int64]
	Symbol db.F[string]
}

// Quote is a shared snapshot unique by symbol and UTC quote time.
type Quote struct {
	ID            int64     `gorm:"primaryKey;autoIncrement"`
	Symbol        string    `gorm:"size:16;not null;uniqueIndex:,composite:symbol_open_time,priority:1"`
	OpenTime      time.Time `gorm:"type:datetime;not null;serializer:market_utc;uniqueIndex:,composite:symbol_open_time,priority:2"`
	Name          string    `gorm:"size:128;not null"`
	Currency      string    `gorm:"size:3;not null"`
	Price         string    `gorm:"type:decimal(22,6);not null"`
	PreviousClose string    `gorm:"type:decimal(22,6);not null"`
	Open          string    `gorm:"type:decimal(22,6);not null"`
	High          string    `gorm:"type:decimal(22,6);not null"`
	Low           string    `gorm:"type:decimal(22,6);not null"`
	ChangePercent string    `gorm:"type:decimal(22,6);not null"`
	Volume        int64     `gorm:"not null"`
	CreatedAt     time.Time
}

func (Quote) TableName() string { return "market_quotes" }

type QuoteFilter struct {
	ID       db.F[int64]
	Symbol   db.F[string]
	OpenTime db.F[string]
}
