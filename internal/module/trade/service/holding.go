package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"github.com/51open-net/tradenest/internal/module/trade"
	"github.com/51open-net/tradenest/internal/module/trade/model"
	"github.com/51open-net/tradenest/pkg/db"
)

var holdingDecimal = regexp.MustCompile(`^[0-9]{1,16}(\.[0-9]{1,6})?$`)

func normalizeHolding(d *model.Holding) error {
	if err := normalizeBroker(&d.Broker, trade.ErrInvalidHolding); err != nil {
		return err
	}
	d.Name = strings.TrimSpace(d.Name)
	d.Currency = strings.ToUpper(strings.TrimSpace(d.Currency))
	symbol, err := model.HoldingSymbol(d.Symbol, d.Currency)
	if err != nil {
		return fmt.Errorf("%w: %w", trade.ErrInvalidHolding, err)
	}
	d.Symbol = symbol
	d.Quantity = strings.TrimSpace(d.Quantity)
	d.CostPrice = strings.TrimSpace(d.CostPrice)
	switch {
	case d.AssetType != "stock" && d.AssetType != "fund" && d.AssetType != "etf":
		return fmt.Errorf("%w: 请选择股票、基金或 ETF", trade.ErrInvalidHolding)
	case !utf8.ValidString(d.Name) || utf8.RuneCountInString(d.Name) > 128:
		return fmt.Errorf("%w: 名称不能超过 128 个字符", trade.ErrInvalidHolding)
	case d.Currency != "CNY" && d.Currency != "HKD" && d.Currency != "USD":
		return fmt.Errorf("%w: 请选择人民币、港元或美元", trade.ErrInvalidHolding)
	case !holdingDecimal.MatchString(d.Quantity) || strings.Trim(d.Quantity, "0.") == "":
		return fmt.Errorf("%w: 持仓数量须为正数，整数最多 16 位，小数最多 6 位", trade.ErrInvalidHolding)
	case !holdingDecimal.MatchString(d.CostPrice):
		return fmt.Errorf("%w: 单位成本须为非负数，整数最多 16 位，小数最多 6 位", trade.ErrInvalidHolding)
	}
	if d.CurrentPrice != nil {
		price := strings.TrimSpace(*d.CurrentPrice)
		switch {
		case price == "":
			d.CurrentPrice = nil
		case !holdingDecimal.MatchString(price):
			return fmt.Errorf("%w: 现价或净值须为非负数，整数最多 16 位，小数最多 6 位", trade.ErrInvalidHolding)
		default:
			d.CurrentPrice = &price
		}
	}
	return nil
}

func (s *Service) ListHoldings(ctx context.Context, userID int64) ([]*model.Holding, error) {
	if err := checkUser(ctx, userID); err != nil {
		return nil, err
	}
	rows, err := s.holdings.Find(ctx, &model.HoldingFilter{UserID: db.Eq(userID)}, db.WithOrder("-updated_at,-id", nil))
	if err != nil {
		return nil, fmt.Errorf("list holdings: %w", err)
	}
	return rows, nil
}

func (s *Service) SaveHolding(ctx context.Context, userID int64, d model.Holding) (int64, error) {
	if err := checkUser(ctx, userID); err != nil {
		return 0, err
	}
	if d.ID < 0 {
		return 0, fmt.Errorf("%w: 持仓编号无效", trade.ErrInvalidHolding)
	}
	if err := normalizeHolding(&d); err != nil {
		return 0, err
	}
	var err error
	if d.ID == 0 {
		d.Model = db.Model{}
		d.UserID = userID
		err = s.holdings.Create(ctx, &d)
	} else {
		filter := &model.HoldingFilter{UserID: db.Eq(userID), ID: db.Eq(d.ID)}
		var rows int64
		rows, err = s.holdings.Update(ctx, filter, map[string]any{
			"broker":     d.Broker,
			"asset_type": d.AssetType, "symbol": d.Symbol, "name": d.Name, "currency": d.Currency,
			"quantity": d.Quantity, "cost_price": d.CostPrice, "current_price": d.CurrentPrice,
		})
		if err == nil && rows == 0 {
			// MySQL also reports zero rows for an unchanged position.
			_, err = s.holdings.FindOne(ctx, filter)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return 0, trade.ErrHoldingNotFound
			}
		}
	}
	if err != nil {
		var mysqlErr *mysql.MySQLError
		if errors.Is(err, gorm.ErrDuplicatedKey) || (errors.As(err, &mysqlErr) && mysqlErr.Number == 1062) {
			return 0, trade.ErrDuplicateHolding
		}
		return 0, fmt.Errorf("save holding: %w", err)
	}
	return d.ID, nil
}

func (s *Service) DeleteHolding(ctx context.Context, userID, id int64) error {
	if err := checkUser(ctx, userID); err != nil {
		return err
	}
	if id <= 0 {
		return fmt.Errorf("%w: 持仓编号无效", trade.ErrInvalidHolding)
	}
	rows, err := s.holdings.Delete(ctx, &model.HoldingFilter{UserID: db.Eq(userID), ID: db.Eq(id)})
	if err != nil {
		return fmt.Errorf("delete holding: %w", err)
	}
	if rows == 0 {
		return trade.ErrHoldingNotFound
	}
	return nil
}
