package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/samber/do/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/51open-net/tradenest/internal/module/market"
	"github.com/51open-net/tradenest/internal/module/market/dao"
	"github.com/51open-net/tradenest/internal/module/market/model"
)

type transport func(*http.Request) (*http.Response, error)

func (fn transport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func testService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "market.db")))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	if err := dao.Migrate(db); err != nil {
		t.Fatal(err)
	}
	i := do.New()
	t.Cleanup(func() { i.Shutdown() })
	do.ProvideValue(i, db)
	do.Provide(i, New)
	s, err := do.Invoke[market.Service](i)
	if err != nil {
		t.Fatal(err)
	}
	return s.(*Service), db
}

func fixture(key, code, at, price string) string {
	f := make([]string, 35)
	f[1], f[2], f[3], f[4], f[5], f[6] = "测试股票", code, price, "12.50", "12.30", "1234.0"
	f[30], f[32], f[33], f[34] = at, "-0.80", "12.80", "12.20"
	return "v_" + key + `="` + strings.Join(f, "~") + `";` + "\n"
}

func TestWatchlist(t *testing.T) {
	ctx := t.Context()
	s, db := testService(t)
	sh := fixture("sh600519", "600519", "20261228150000", "12.40")
	hk := fixture("hk00700", "00700", "2026/12/28 16:08:10", "12.45")
	body := sh + hk
	var path string
	s.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		path = req.URL.Path
		data, err := simplifiedchinese.GBK.NewEncoder().String(body)
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	for _, entry := range []struct {
		user   int64
		symbol string
	}{{1, "600519"}, {1, " sh.600519 "}, {2, "600519"}, {1, "00700"}} {
		if err := s.Follow(ctx, entry.user, entry.symbol); err != nil {
			t.Fatal(err)
		}
	}
	if path != "/q=hk00700" {
		t.Fatal(path)
	}
	check := func(id int64, count int, price string) {
		t.Helper()
		rows, err := s.List(ctx, id)
		if err != nil || len(rows) != count {
			t.Fatalf("list: %v %v", rows, err)
		}
		if count > 0 && !slices.ContainsFunc(rows, func(q model.Quote) bool {
			return q.Symbol == "SH.600519" && q.Name == "测试股票" && q.Price == price && q.Volume == 1234
		}) {
			t.Fatalf("unexpected quotes: %+v", rows)
		}
	}
	check(1, 2, "12.4")
	check(2, 1, "12.4")
	check(3, 0, "")
	body = fixture("sh600519", "600519", "20261228150100", "12.55") + fixture("hk00700", "00999", "2026/12/28 16:08:10", "12.45")
	failed, err := s.Refresh(ctx, 1)
	if err != nil || path != "/q=hk00700,sh600519" || !slices.Equal(failed, []string{"HK.00700"}) {
		t.Fatalf("%s %v %v", path, failed, err)
	}
	check(1, 2, "12.55")
	body = sh
	if _, err := s.Refresh(ctx, 2); err != nil {
		t.Fatal(err)
	}
	check(2, 1, "12.55")
	if err := s.Unfollow(ctx, 1, "SH.600519"); err != nil {
		t.Fatal(err)
	}
	rows, err := s.List(ctx, 1)
	if err != nil || len(rows) != 1 || rows[0].Symbol != "HK.00700" {
		t.Fatalf("%+v %v", rows, err)
	}
	check(2, 1, "12.55")
	var count int64
	if err := db.Model(&model.Quote{}).Count(&count).Error; err != nil || count != 3 {
		t.Fatalf("snapshots: %d %v", count, err)
	}
}

func TestBadQuotes(t *testing.T) {
	s, _ := testService(t)
	ctx := t.Context()
	body := ""
	status := 200
	s.client.Transport = transport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	for _, code := range []string{"", "123", "SZ.600519", "600519,sh600000", "AAPL?", "/"} {
		if !errors.Is(s.Follow(ctx, 1, code), market.ErrSymbol) {
			t.Errorf("accepted %q", code)
		}
	}
	for _, invalid := range []string{"", `v_usAAPL="short";`, fixture("usAAPL", "AAPL.OQ", "bad", "5"), fixture("usAAPL", "AAPL.OQ", "2026-12-24 13:00:01", "NaN"), fixture("usAAPL", "AAPL.OQ", "2026-12-24 13:00:01", "0")} {
		body = invalid
		if !errors.Is(s.Follow(ctx, 1, "AAPL"), market.ErrUnavailable) {
			t.Errorf("accepted %q", invalid)
		}
	}
	symbols, err := s.watches.Symbols(ctx, 1)
	if err != nil || len(symbols) != 0 {
		t.Fatalf("bad watch %v %v", symbols, err)
	}
	body = fixture("usAAPL", "AAPL.OQ", "2026-07-07 13:00:01", "12.4")
	body, err = simplifiedchinese.GBK.NewEncoder().String(body)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Follow(ctx, 1, "aapl"); err != nil {
		t.Fatal(err)
	}
	status = 503
	failed, err := s.Refresh(ctx, 1)
	if err != nil || !slices.Equal(failed, []string{"US.AAPL"}) {
		t.Fatalf("failed %v %v", failed, err)
	}
	rows, err := s.List(ctx, 1)
	if err != nil || len(rows) != 1 || rows[0].OpenTime != time.Date(2026, 7, 7, 17, 0, 1, 0, time.UTC) {
		t.Fatalf("US quote %+v %v", rows, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.Refresh(canceled, 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestTencentLive(t *testing.T) {
	if os.Getenv("TEST_TENCENT_LIVE") != "1" {
		t.Skip("set TEST_TENCENT_LIVE=1 to request public quotes")
	}
	s, _ := testService(t)
	ctx := t.Context()
	symbols := []string{"SH.600519", "SZ.000001", "HK.00700", "US.AAPL"}
	quotes, err := s.fetch(ctx, symbols)
	if err != nil {
		t.Fatal(err)
	}
	for _, symbol := range symbols {
		q, ok := quotes[symbol]
		if !ok {
			t.Fatalf("missing %s", symbol)
		}
		if err := s.watches.Follow(ctx, 1, q); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := s.List(ctx, 1)
	if err != nil || len(rows) != len(symbols) {
		t.Fatalf("quotes %v %v", rows, err)
	}
	for _, q := range rows {
		t.Log(q.Symbol, q.Name, q.Price, q.Currency)
	}
}
