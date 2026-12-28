package dao

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/51open-net/tradenest/internal/module/market"
	"github.com/51open-net/tradenest/internal/module/market/model"
	"github.com/51open-net/tradenest/pkg/db"
)

type minuteKLineDAO struct {
	*db.BaseDAO[model.MinuteKLine, model.KLineFilter]
	conn       *gorm.DB
	aggregator market.KLineAggregator
}

func NewMinuteKLineDao(conn *gorm.DB, aggregator market.KLineAggregator) market.MinuteKLineDAO {
	return &minuteKLineDAO{BaseDAO: db.NewBaseDAO[model.MinuteKLine, model.KLineFilter](conn), conn: conn, aggregator: aggregator}
}

func (d *minuteKLineDAO) LastMinute(ctx context.Context, symbol string) (time.Time, error) {
	rows, err := d.Find(ctx, &model.KLineFilter{Symbol: db.Eq(symbol)}, db.WithField("open_time"), db.WithOrder("-open_time", nil), db.WithPaging(1, 1))
	if err != nil || len(rows) == 0 {
		return time.Time{}, err
	}
	return rows[0].OpenTime, nil
}

func (d *minuteKLineDAO) SaveMinutes(ctx context.Context, rows []model.MinuteKLine) error {
	if len(rows) == 0 {
		return nil
	}
	return d.Transaction(ctx, func(tx *gorm.DB) error {
		if err := saveMinutes(ctx, tx, rows); err != nil {
			return err
		}
		return d.aggregator.Update(klineTx{tx, true}, rows)
	})
}

type klineTx struct {
	tx    *gorm.DB
	write bool
}

func (d *minuteKLineDAO) WithKLines(ctx context.Context, write bool, fn func(market.KLineTx) error) error {
	return d.Transaction(ctx, func(tx *gorm.DB) error { return fn(klineTx{tx, write}) })
}

func (d *minuteKLineDAO) MinuteSymbols(ctx context.Context) ([]string, error) {
	var symbols []string
	err := d.conn.WithContext(ctx).Model(&model.MinuteKLine{}).Distinct("symbol").Pluck("symbol", &symbols).Error
	return symbols, err
}

// SUBSTR operates on UTC DATETIME text in both MySQL and SQLite.
func (d *minuteKLineDAO) MinuteHours(ctx context.Context, symbol string, since time.Time) ([]time.Time, error) {
	q := d.conn.WithContext(ctx).Model(&model.MinuteKLine{}).Where("symbol = ?", symbol)
	if !since.IsZero() {
		q = q.Where("open_time >= ?", since.UTC().Format(time.DateTime))
	}
	var keys []string
	if err := q.Select("DISTINCT SUBSTR(open_time, 1, 13) AS hour_key").Order("hour_key").Scan(&keys).Error; err != nil {
		return nil, err
	}
	hours := make([]time.Time, len(keys))
	for i, key := range keys {
		at, err := time.Parse("2006-01-02 15", key)
		if err != nil {
			return nil, fmt.Errorf("parse minute hour: %w", err)
		}
		hours[i] = at
	}
	return hours, nil
}

func (t klineTx) query(symbol string, start, end time.Time) *gorm.DB {
	q := t.tx.Where("symbol = ? AND open_time >= ? AND open_time < ?", symbol, start.UTC().Format(time.DateTime), end.UTC().Format(time.DateTime)).Order("open_time")
	if t.write {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	return q
}

func (t klineTx) Minutes(symbol string, start, end time.Time) ([]model.MinuteKLine, error) {
	var rows []model.MinuteKLine
	err := t.query(symbol, start, end).Find(&rows).Error
	return rows, err
}

func (t klineTx) Hours(day market.TradingDay) ([]model.HourKLine, error) {
	var rows []model.HourKLine
	err := t.query(day.Symbol, day.Start, day.End).Find(&rows).Error
	return rows, err
}

func (t klineTx) Day(day market.TradingDay) (*model.DayKLine, error) {
	var rows []model.DayKLine
	err := t.query(day.Symbol, day.Start, day.End).Limit(1).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func aggregateUpsert() db.Option {
	return db.WithClauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "symbol"}, {Name: "open_time"}},
		DoUpdates: clause.AssignmentColumns([]string{"open", "high", "low", "close", "volume", "source"}),
	})
}

func (t klineTx) SaveHours(rows []model.HourKLine) error {
	return NewHourKLineDao(t.tx).CreateInBatches(t.tx.Statement.Context, rows, 100, aggregateUpsert())
}

func (t klineTx) SaveDay(row *model.DayKLine) error {
	return NewDayKLineDao(t.tx).Create(t.tx.Statement.Context, row, aggregateUpsert())
}

func saveMinutes(ctx context.Context, tx *gorm.DB, rows []model.MinuteKLine) error {
	updates := clause.AssignmentColumns([]string{"open", "high", "low", "close", "volume", "source"})
	if rows[0].Source == "tencent" {
		// Preserve complete OHLC data when only closing prices are available.
		updates = clause.AssignmentColumns([]string{"close", "volume"})
		for i, assignment := range updates {
			incoming := assignment.Value
			if tx.Dialector.Name() == "mysql" {
				incoming = gorm.Expr("VALUES(?)", assignment.Column)
			}
			updates[i].Value = gorm.Expr("CASE WHEN source = 'tencent' THEN ? ELSE ? END", incoming, assignment.Column)
		}
	}
	return db.NewBaseDAO[model.MinuteKLine, model.KLineFilter](tx).CreateInBatches(ctx, rows, 100, omitID, db.WithClauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "symbol"}, {Name: "open_time"}},
		DoUpdates: updates,
	}))
}
