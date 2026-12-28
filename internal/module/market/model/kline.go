package model

import (
	"time"

	"github.com/51open-net/tradenest/pkg/db"
)

// KLineFilter uses UTC DATETIME text for the market_utc columns.
type KLineFilter struct {
	ID       db.F[int64]
	Symbol   db.F[string]
	OpenTime db.F[string]
}

// MinuteKLine uses the provider's minute label in UTC.
type MinuteKLine struct {
	ID       int64     `gorm:"primaryKey;autoIncrement"`
	Symbol   string    `gorm:"size:16;not null;uniqueIndex:,composite:symbol_open_time,priority:1"`
	OpenTime time.Time `gorm:"type:datetime;not null;serializer:market_utc;uniqueIndex:,composite:symbol_open_time,priority:2"`
	Open     *string   `gorm:"type:decimal(22,6)"`
	High     *string   `gorm:"type:decimal(22,6)"`
	Low      *string   `gorm:"type:decimal(22,6)"`
	Source   string    `gorm:"size:16;not null"`
	Close    string    `gorm:"type:decimal(22,6);not null"`
	Volume   int64     `gorm:"not null"`
}

func (MinuteKLine) TableName() string { return "market_kline_minute" }

// HourKLine starts at the exchange's local clock hour, stored in UTC.
type HourKLine MinuteKLine

func (HourKLine) TableName() string { return "market_kline_hour" }

// DayKLine starts at the exchange's local midnight, stored in UTC.
type DayKLine MinuteKLine

func (DayKLine) TableName() string { return "market_kline_day" }
