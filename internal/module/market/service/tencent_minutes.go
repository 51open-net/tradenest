package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/51open-net/tradenest/internal/module/market"
	"github.com/51open-net/tradenest/internal/module/market/model"
)

type minuteDay struct {
	Date   string   `json:"date"`
	Points []string `json:"data"`
}

func (s *Service) tencentMinutes(ctx context.Context, symbol string, start, end time.Time, days int) ([]model.MinuteKLine, error) {
	key := strings.ToLower(symbol[:2]) + symbol[3:]
	endpoint := "day"
	zone := beijing
	if days == 1 {
		endpoint = "minute"
	}
	if strings.HasPrefix(symbol, "US.") {
		endpoint = "UsMinute"
		zone = model.ExchangeZone("USD")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://web.ifzq.gtimg.cn/appstock/app/"+endpoint+"/query?code="+key, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var payload struct {
		Code int `json:"code"`
		Data map[string]struct {
			Data json.RawMessage `json:"data"`
		} `json:"data"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload) != nil || payload.Code != 0 {
		return nil, market.ErrUnavailable
	}
	raw := payload.Data[key].Data
	var sessions []minuteDay
	if endpoint == "day" {
		if err := json.Unmarshal(raw, &sessions); err != nil {
			return nil, market.ErrUnavailable
		}
		slices.Reverse(sessions)
	} else {
		var session minuteDay
		if err := json.Unmarshal(raw, &session); err != nil {
			return nil, market.ErrUnavailable
		}
		sessions = []minuteDay{session}
	}
	if len(sessions) == 0 {
		return nil, market.ErrUnavailable
	}
	var rows []model.MinuteKLine
	for _, day := range sessions {
		var prior int64
		for _, point := range day.Points {
			f := strings.Fields(point)
			if len(f) < 3 || !decimal.MatchString(f[1]) {
				return nil, market.ErrUnavailable
			}
			at, err := time.ParseInLocation("200601021504", day.Date+f[0], zone)
			if err != nil {
				return nil, market.ErrUnavailable
			}
			total, err := strconv.ParseInt(f[2], 10, 64)
			if err != nil || total < prior {
				return nil, market.ErrUnavailable
			}
			// Compute the delta before filtering so the first selected minute is accurate.
			n := total - prior
			prior = total
			if at.Before(start) || at.After(end) || strings.Trim(f[1], "0.") == "" {
				continue
			}
			if len(rows) > 0 && !rows[len(rows)-1].OpenTime.Before(at) {
				return nil, market.ErrUnavailable
			}
			rows = append(rows, model.MinuteKLine{Symbol: symbol, OpenTime: at.UTC(), Close: f[1], Volume: n, Source: "tencent"})
		}
	}
	return rows, nil
}
