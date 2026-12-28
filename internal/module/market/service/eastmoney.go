package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/51open-net/tradenest/internal/module/market"
	"github.com/51open-net/tradenest/internal/module/market/model"
)

var beijing = model.ExchangeZone("CNY")

type trendResponse struct {
	RC   int `json:"rc"`
	Data *struct {
		Code   string   `json:"code"`
		Market int      `json:"market"`
		Trends []string `json:"trends"`
	} `json:"data"`
}

func (s *Service) fetchMinutes(ctx context.Context, symbol string, days int) ([]string, error) {
	exchange, code, ok := strings.Cut(symbol, ".")
	if !ok {
		return nil, market.ErrSymbol
	}
	ids := map[string][]int{"SH": {1}, "SZ": {0}, "HK": {116}, "US": {105, 106, 107}}[exchange]
	// US tickers may be listed on Nasdaq, NYSE or AMEX.
	for _, id := range ids {
		endpoint := fmt.Sprintf("https://push2his.eastmoney.com/api/qt/stock/trends2/get?fields1=f1,f2,f3,f4,f5,f6,f7,f8,f9,f10,f11,f12,f13&fields2=f51,f52,f53,f54,f55,f56,f57,f58&iscr=0&ndays=%d&secid=%d.%s", days, id, code)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		resp, err := s.client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("request minute data: %w", err)
		}
		var payload trendResponse
		err = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("minute HTTP status %d", resp.StatusCode)
		}
		if err != nil {
			return nil, fmt.Errorf("decode minute data: %w", err)
		}
		data := payload.Data
		if data == nil {
			continue
		}
		if payload.RC != 0 || data.Code != code || data.Market != id {
			return nil, market.ErrUnavailable
		}
		return data.Trends, nil
	}
	return nil, market.ErrUnavailable
}

// Eastmoney timestamps are in Beijing time, including US sessions.
func parseMinutes(symbol string, lines []string, start, end time.Time) ([]model.MinuteKLine, error) {
	var rows []model.MinuteKLine
	for _, line := range lines {
		f := strings.Split(line, ",")
		if len(f) < 6 {
			return nil, market.ErrUnavailable
		}
		at, err := time.ParseInLocation("2006-01-02 15:04", f[0], beijing)
		if err != nil {
			return nil, market.ErrUnavailable
		}
		if at.Before(start) || at.After(end) {
			continue
		}
		for _, price := range f[1:5] {
			if !decimal.MatchString(price) {
				return nil, market.ErrUnavailable
			}
		}
		n, err := strconv.ParseInt(f[5], 10, 64)
		if err != nil || n < 0 || strings.Trim(f[2], "0.") == "" {
			return nil, market.ErrUnavailable
		}
		row := model.MinuteKLine{Symbol: symbol, OpenTime: at.UTC(), Close: f[2], High: &f[3], Low: &f[4], Volume: n, Source: "eastmoney"}
		if strings.Trim(f[1], "0.") != "" {
			row.Open = &f[1]
		}
		if len(rows) > 0 && !rows[len(rows)-1].OpenTime.Before(at) {
			return nil, market.ErrUnavailable
		}
		rows = append(rows, row)
	}
	return rows, nil
}
