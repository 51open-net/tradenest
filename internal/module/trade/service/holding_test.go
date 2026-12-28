package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/51open-net/tradenest/internal/module/trade"
	"github.com/51open-net/tradenest/internal/module/trade/model"
)

func TestHoldingValidation(t *testing.T) {
	d := model.Holding{AssetType: "stock", Symbol: " aapl ", Currency: " usd ", Quantity: "0.000001", CostPrice: "0"}
	for _, kind := range []string{"stock", "fund", "etf"} {
		d.AssetType = kind
		if err := normalizeHolding(&d); err != nil || d.Symbol != "US.AAPL" || d.Currency != "USD" {
			t.Fatalf("normalize %s = %+v, %v", kind, d, err)
		}
	}
	s := &Service{}
	for _, edit := range []func(*model.Holding){
		func(d *model.Holding) { d.AssetType = "other" },
		func(d *model.Holding) { d.Broker = "券\n商" },
		func(d *model.Holding) { d.Symbol = " " },
		func(d *model.Holding) { d.Symbol = "US." },
		func(d *model.Holding) { d.Symbol = "HK.00700" },
		func(d *model.Holding) { d.Symbol = strings.Repeat("A", 62) },
		func(d *model.Holding) { d.Currency = "" },
		func(d *model.Holding) { d.Quantity = "0.00" },
		func(d *model.Holding) { d.Quantity = "1.1234567" },
		func(d *model.Holding) { d.CostPrice = "-1" },
		func(d *model.Holding) { d.CostPrice = "10000000000000000" },
		func(d *model.Holding) { d.CurrentPrice = new("1e2") },
	} {
		bad := d
		edit(&bad)
		for _, id := range []int64{0, 42} {
			bad.ID = id
			if _, err := s.SaveHolding(t.Context(), 7, bad); !errors.Is(err, trade.ErrInvalidHolding) {
				t.Fatalf("SaveHolding(%+v) error = %v", bad, err)
			}
		}
	}
	if err := s.DeleteHolding(t.Context(), 7, 0); !errors.Is(err, trade.ErrInvalidHolding) {
		t.Fatalf("delete invalid id: %v", err)
	}
	if _, err := s.ListHoldings(t.Context(), 0); !errors.Is(err, trade.ErrInvalidTrade) {
		t.Fatalf("list invalid user: %v", err)
	}
}
