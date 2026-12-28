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
	aggregator market.KLineAggregator
}

func NewMinuteKLineDao(conn *gorm.DB, aggregator market.KLineAggregator) market.MinuteKLineDAO {
	return &minuteKLineDAO{BaseDAO: db.NewBaseDAO[model.MinuteKLine, model.KLineFilter](conn), aggregator: aggregator}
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
		seen := make(map[market.TradingDay]bool)
		for _, row := range rows {
			day := d.aggregator.TradingDay(row)
			if !seen[day] {
				if err := updateAggregates(tx, day, d.aggregator); err != nil {
					return err
				}
				seen[day] = true
			}
		}
		return nil
	})
}

// Read back the locked rows so corrections and partial pulls include minutes
// retained by the upsert, then persist both aggregates in the same transaction.
func updateAggregates(tx *gorm.DB, day market.TradingDay, aggregator market.KLineAggregator) error {
	var minutes []model.MinuteKLine
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("symbol = ? AND open_time >= ? AND open_time < ?", day.Symbol, day.Start.Format(time.DateTime), day.End.Format(time.DateTime)).
		Order("open_time").Find(&minutes).Error
	if err != nil {
		return fmt.Errorf("load minutes for %s: %w", day.Symbol, err)
	}
	hours, daily, err := aggregator.Aggregate(day, minutes)
	if err != nil {
		return err
	}
	upsert := clause.OnConflict{
		Columns:   []clause.Column{{Name: "symbol"}, {Name: "open_time"}},
		DoUpdates: clause.AssignmentColumns([]string{"open", "high", "low", "close", "volume", "source"}),
	}
	ctx := tx.Statement.Context
	if err := NewHourKLineDao(tx).CreateInBatches(ctx, hours, 100, db.WithClauses(upsert)); err != nil {
		return fmt.Errorf("save hourly K lines for %s: %w", day.Symbol, err)
	}
	if err := NewDayKLineDao(tx).Create(ctx, &daily, db.WithClauses(upsert)); err != nil {
		return fmt.Errorf("save daily K line for %s: %w", day.Symbol, err)
	}
	return nil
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
