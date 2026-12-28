package model

import (
	"errors"
	"math/big"
)

// Apply updates a holding in execution order. A zero balance closes the position.
func (h *Holding) Apply(t *Trade) (closed bool, err error) {
	qty, cost := new(big.Rat), new(big.Rat)
	if h.Quantity != "" {
		if _, ok := qty.SetString(h.Quantity); !ok {
			return false, errors.New("持仓数量无效")
		}
		if _, ok := cost.SetString(h.CostPrice); !ok {
			return false, errors.New("持仓成本无效")
		}
	}
	units := new(big.Rat).SetInt64(t.Quantity)
	switch t.Action {
	case ActionBuy, ActionAdd:
		price, ok := new(big.Rat).SetString(t.Price)
		if !ok {
			return false, errors.New("成交价无效")
		}
		total := cost.Mul(cost, qty)
		total.Add(total, price.Mul(price, units))
		qty.Add(qty, units)
		if qty.Cmp(big.NewRat(10000000000000000, 1)) >= 0 {
			return false, errors.New("持仓数量超出上限")
		}
		h.CostPrice = total.Quo(total, qty).FloatString(6)
	case ActionSell, ActionReduce:
		if qty.Cmp(units) < 0 {
			return false, errors.New("持仓不足，请核对成交数量或先补录期初持仓")
		}
		qty.Sub(qty, units)
	default:
		return false, errors.New("交易动作无效")
	}
	if h.Name == "" {
		h.Name = t.Name
	}
	h.Quantity = qty.FloatString(6)
	return qty.Sign() == 0, nil
}
