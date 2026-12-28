package model

import "testing"

func TestValuation(t *testing.T) {
	for _, tc := range []struct {
		quantity, cost         string
		price                  *string
		value, profit, percent string
	}{
		{"10", "1", nil, "", "", ""},
		{"10", "0", new("1.0005"), "10.01", "10.01", ""},
		{"100.25", "2", new("1.50"), "150.38", "-50.13", "-25.00"},
		{"1", "1", new("0"), "0.00", "-1.00", "-100.00"},
		{"9999999999999999", "1", new("1.000001"), "10000009999999999.00", "10000000000.00", "0.00"},
	} {
		d := Holding{Quantity: tc.quantity, CostPrice: tc.cost, CurrentPrice: tc.price}
		value, profit, percent := d.Valuation()
		if value != tc.value || profit != tc.profit || percent != tc.percent {
			t.Errorf("Valuation(%+v) = %s, %s, %s", tc, value, profit, percent)
		}
	}
}
