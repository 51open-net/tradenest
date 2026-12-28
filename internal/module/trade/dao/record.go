package dao

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/51open-net/tradenest/internal/module/trade"
	"github.com/51open-net/tradenest/internal/module/trade/model"
)

// Record commits only new trades and their corresponding balances together.
func (d *tradeDAO) Record(ctx context.Context, records []*model.Trade) (int64, error) {
	if len(records) == 0 {
		return 0, nil
	}
	var count int64
	err := d.Transaction(ctx, func(tx *gorm.DB) error {
		fresh, err := newRecords(tx, records)
		if err != nil || len(fresh) == 0 {
			return err
		}
		slices.SortStableFunc(fresh, func(a, b *model.Trade) int {
			return a.TradedAt.Compare(b.TradedAt)
		})
		if err := applyHoldings(tx, fresh); err != nil {
			return err
		}
		// A concurrent duplicate must roll back the balance changes too.
		if err := tx.CreateInBatches(fresh, 200).Error; err != nil {
			return err
		}
		count = int64(len(fresh))
		return nil
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}

func newRecords(tx *gorm.DB, records []*model.Trade) ([]*model.Trade, error) {
	userID := records[0].UserID
	var keys []string
	for _, r := range records {
		if r.UserID != userID {
			return nil, trade.ErrInvalidTrade
		}
		if r.ImportKey != nil {
			keys = append(keys, *r.ImportKey)
		}
	}
	if len(keys) == 0 {
		return records, nil
	}
	var saved []string
	if err := tx.Model(&model.Trade{}).Where("user_id = ? AND import_key IN ?", userID, keys).Pluck("import_key", &saved).Error; err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(saved))
	for _, k := range saved {
		seen[k] = true
	}
	var fresh []*model.Trade
	for _, r := range records {
		if r.ImportKey != nil {
			if seen[*r.ImportKey] {
				continue
			}
			seen[*r.ImportKey] = true
		}
		fresh = append(fresh, r)
	}
	return fresh, nil
}

func holdingCurrency(currency string) string {
	switch strings.ToUpper(currency) {
	case "人民币", "人民币元", "CNY", "RMB":
		return "CNY"
	case "港元", "港币", "HKD":
		return "HKD"
	case "美元", "美金", "USD":
		return "USD"
	}
	return ""
}

func applyHoldings(tx *gorm.DB, records []*model.Trade) error {
	type key struct{ symbol, currency, assetType, broker string }
	balances := make(map[key]*model.Holding)
	userID := records[0].UserID
	for _, r := range records {
		currency := holdingCurrency(r.Currency)
		if currency == "" {
			return fmt.Errorf("%w: %s 币种无法识别", trade.ErrInvalidTrade, r.Symbol)
		}
		symbol, err := model.HoldingSymbol(r.Symbol, currency)
		if err != nil {
			return fmt.Errorf("%w: %s %w", trade.ErrInvalidTrade, r.Symbol, err)
		}
		k := key{symbol, currency, r.AssetType, r.Broker}
		h := balances[k]
		if h == nil {
			query := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("user_id = ? AND symbol = ? AND currency = ? AND broker = ?", userID, k.symbol, k.currency, k.broker)
			if k.assetType != "" {
				query = query.Where("asset_type = ?", k.assetType)
			}
			var matches []*model.Holding
			if err := query.Find(&matches).Error; err != nil {
				return err
			}
			switch len(matches) {
			case 0:
				kind := k.assetType
				if kind == "" {
					kind = "stock"
				}
				h = &model.Holding{UserID: userID, AssetType: kind, Symbol: k.symbol, Currency: k.currency, Broker: k.broker}
			case 1:
				h = matches[0]
			default:
				return fmt.Errorf("%w: %s 对应多种持仓类型，无法自动匹配", trade.ErrInvalidTrade, k.symbol)
			}
			balances[k] = h
		}
		r.AssetType = h.AssetType
		closed, err := h.Apply(r)
		if err != nil {
			return fmt.Errorf("%w: %s %s %w", trade.ErrInvalidTrade, k.symbol, k.currency, err)
		}
		if closed {
			if h.ID != 0 {
				if err := tx.Where("user_id = ?", userID).Delete(h).Error; err != nil {
					return err
				}
			}
			// A later purchase in this batch starts a new position of the same type.
			balances[k] = &model.Holding{UserID: userID, AssetType: h.AssetType, Symbol: k.symbol, Currency: k.currency, Broker: k.broker}
		}
	}
	for _, h := range balances {
		if h.Quantity == "" {
			continue
		}
		if h.ID == 0 {
			if err := tx.Create(h).Error; err != nil {
				return err
			}
		} else if err := tx.Model(h).Where("user_id = ?", userID).
			Select("Quantity", "CostPrice", "Name").Updates(h).Error; err != nil {
			return err
		}
	}
	return nil
}
