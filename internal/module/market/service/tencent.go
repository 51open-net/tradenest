package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"

	"github.com/51open-net/tradenest/internal/module/market"
	"github.com/51open-net/tradenest/internal/module/market/model"
)

var (
	mainland = regexp.MustCompile(`^[036][0-9]{5}$`)
	hongKong = regexp.MustCompile(`^[0-9]{5}$`)
	us       = regexp.MustCompile(`^[A-Z]{1,6}$`)
	decimal  = regexp.MustCompile(`^[0-9]{1,16}(\.[0-9]{1,6})?$`)
	volume   = regexp.MustCompile(`^[0-9]+(\.0+)?$`)
)

// Normalize both bare tickers and the canonical symbols returned by the API.
func normalize(input string) (string, error) {
	input = strings.ToUpper(strings.TrimSpace(input))
	prefix, code, qualified := strings.Cut(input, ".")
	if !qualified {
		code = input
	}
	var exchange string
	switch {
	case mainland.MatchString(code):
		exchange = "SZ"
		if code[0] == '6' {
			exchange = "SH"
		}
	case hongKong.MatchString(code):
		exchange = "HK"
	case us.MatchString(code):
		exchange = "US"
	default:
		return "", market.ErrSymbol
	}
	if qualified && prefix != exchange {
		return "", market.ErrSymbol
	}
	return exchange + "." + code, nil
}

func (s *Service) fetch(ctx context.Context, symbols []string) (map[string]model.Quote, error) {
	keys := make([]string, 0, len(symbols))
	requested := make(map[string]string, len(symbols))
	for _, symbol := range symbols {
		key := strings.ToLower(symbol[:2]) + symbol[3:]
		keys = append(keys, key)
		requested["v_"+key] = symbol
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://qt.gtimg.cn/q="+strings.Join(keys, ","), nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch quotes: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("quote HTTP status %d", resp.StatusCode)
	}
	const limit = 1 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read quotes: %w", err)
	}
	if len(body) > limit {
		return nil, fmt.Errorf("quote response too large")
	}
	decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes(body)
	if err != nil {
		return nil, fmt.Errorf("decode quotes: %w", err)
	}
	quotes := make(map[string]model.Quote)
	for line := range strings.SplitSeq(string(decoded), ";") {
		key, data, ok := strings.Cut(strings.TrimSpace(line), `="`)
		symbol, known := requested[key]
		if !ok || !known || !strings.HasSuffix(data, `"`) {
			continue
		}
		if quote, ok := parseQuote(symbol, strings.Split(strings.TrimSuffix(data, `"`), "~")); ok {
			quotes[symbol] = quote
		}
	}
	return quotes, nil
}

func parseQuote(symbol string, f []string) (model.Quote, bool) {
	var empty model.Quote
	if len(f) < 35 || strings.TrimSpace(f[1]) == "" || strings.ContainsRune(f[1], utf8.RuneError) || utf8.RuneCountInString(f[1]) > 128 {
		return empty, false
	}
	code := f[2]
	layout, currency := "20060102150405", "CNY"
	switch symbol[:2] {
	case "HK":
		layout, currency = "2006/01/02 15:04:05", "HKD"
	case "US":
		code, _, _ = strings.Cut(code, ".")
		layout, currency = time.DateTime, "USD"
	}
	if code != symbol[3:] {
		return empty, false
	}
	at, err := time.ParseInLocation(layout, f[30], model.ExchangeZone(currency))
	if err != nil || at.Unix() <= 0 {
		return empty, false
	}
	for _, v := range []string{f[3], f[4], f[5], f[33], f[34], strings.TrimPrefix(f[32], "-")} {
		if !decimal.MatchString(v) {
			return empty, false
		}
	}
	if strings.Trim(f[3], "0.") == "" || !volume.MatchString(f[6]) {
		return empty, false
	}
	units, _, _ := strings.Cut(f[6], ".")
	n, err := strconv.ParseInt(units, 10, 64)
	if err != nil {
		return empty, false
	}
	return model.Quote{
		Symbol: symbol, Name: f[1], Currency: currency, OpenTime: at.UTC(),
		Price: f[3], PreviousClose: f[4], Open: f[5], High: f[33], Low: f[34], ChangePercent: f[32], Volume: n,
	}, true
}
