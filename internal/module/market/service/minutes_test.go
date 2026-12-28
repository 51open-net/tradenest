package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/51open-net/tradenest/internal/module/market"
	"github.com/51open-net/tradenest/internal/module/market/model"
)

func TestMinutePull(t *testing.T) {
	s, db := testService(t)
	ctx := t.Context()
	watches := []model.Watch{{UserID: 1, Symbol: "SH.600519"}, {UserID: 2, Symbol: "SH.600519"}, {UserID: 3, Symbol: "US.AAPL"}}
	if err := db.Create(&watches).Error; err != nil {
		t.Fatal(err)
	}
	const data = `{"rc":0,"data":{"code":"600519","market":1,"trends":["2025-01-06 09:30,0.00,12,12,12,30","2025-01-06 09:31,12,13,13,11,10","2025-01-06 09:32,13,14,14,12,15"]}}`
	reply := data
	calls := 0
	days := "5"
	s.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Host != "push2his.eastmoney.com" {
			return nil, market.ErrUnavailable
		}
		query := req.URL.Query()
		if query.Get("secid") != "1.600519" || query.Get("ndays") != days {
			t.Fatalf("query %s", query)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})
	at := time.Date(2025, 1, 6, 9, 30, 0, 0, beijing)
	end := at.Add(time.Minute)
	if _, err := s.PullMinutes(ctx, 1, "AAPL", at, end); !errors.Is(err, market.ErrSymbol) {
		t.Fatal(err)
	}
	if _, err := s.PullMinutes(ctx, 1, "", end, at); !errors.Is(err, market.ErrRange) {
		t.Fatal(err)
	}
	if _, err := s.PullMinutes(ctx, 1, "", at.Add(time.Second), end); !errors.Is(err, market.ErrRange) {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatal("called source for invalid input")
	}
	results, err := s.PullMinutes(ctx, 1, "", at, end)
	if err != nil || len(results) != 1 || results[0].Count != 2 || !results[0].First.Equal(at) || !results[0].Last.Equal(end) {
		t.Fatalf("%+v %v", results, err)
	}
	reply = strings.Replace(data, "13,13,11,10", "12.5,13,11,11", 1)
	results, err = s.PullMinutes(ctx, 1, "600519", end, end)
	if err != nil || results[0].Count != 1 {
		t.Fatalf("%+v %v", results, err)
	}
	var rows []model.MinuteKLine
	if err := db.Order("open_time").Find(&rows).Error; err != nil || len(rows) != 2 || rows[0].OpenTime != at.UTC() || rows[0].Open != nil || rows[1].Close != "12.5" || rows[1].Volume != 11 {
		t.Fatalf("%+v %v", rows, err)
	}
	var stored string
	if err := db.Raw("SELECT MIN(open_time) FROM market_kline_minute").Scan(&stored).Error; err != nil || stored != "2025-01-06 01:30:00" {
		t.Fatalf("stored open_time = %q, err = %v", stored, err)
	}
	reply = strings.Replace(data, "600519", "600000", 1)
	results, err = s.PullMinutes(ctx, 1, "", at, end)
	if err != nil || results[0].Err == nil {
		t.Fatalf("%+v %v", results, err)
	}
	reply = data
	days = "1"
	calls = 0
	s.syncWatched(ctx, slog.Default(), at.Add(3*time.Minute))
	last, err := s.minutes.LastMinute(ctx, "SH.600519")
	if err != nil || calls != 1 || !last.Equal(at.Add(2*time.Minute)) {
		t.Fatalf("%v calls=%d err=%v", last, calls, err)
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	s.RunMinuteSync(ctx, slog.Default())
}

func TestSessionActive(t *testing.T) {
	for _, tc := range []struct {
		symbol, when string
		want         bool
	}{
		{"SH.600519", "2025-01-06 09:30", true},
		{"SZ.000001", "2025-01-06 12:15", false},
		{"HK.00700", "2025-01-06 16:25", true},
		{"US.AAPL", "2025-01-06 21:30", false},
		{"US.AAPL", "2025-07-07 21:30", true},
		{"US.AAPL", "2025-07-12 02:00", true},
		{"US.AAPL", "2025-07-12 22:00", false},
	} {
		at, err := time.ParseInLocation("2006-01-02 15:04", tc.when, beijing)
		if err != nil || sessionActive(tc.symbol, at) != tc.want {
			t.Errorf("%+v %v", tc, err)
		}
	}
}

func TestMinuteFallback(t *testing.T) {
	s, db := testService(t)
	ctx := t.Context()
	s.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "push2his.eastmoney.com" {
			return nil, io.EOF
		}
		const body = `{"code":0,"data":{"usAAPL":{"data":{"date":"20250707","data":["0930 120 230","0931 121 241"]}}}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	at := time.Date(2025, 7, 7, 21, 31, 0, 0, beijing)
	pull := func() {
		t.Helper()
		r := s.syncMinutes(ctx, "US.AAPL", at, at, 5)
		if r.Err != nil || r.Count != 1 || r.Source != "tencent" {
			t.Fatalf("%+v", r)
		}
	}
	pull()
	pull()
	var row model.MinuteKLine
	if err := db.First(&row).Error; err != nil || row.Volume != 11 || row.Open != nil || row.Close != "121" {
		t.Fatalf("%+v %v", row, err)
	}
	high := "123"
	row.High = &high
	row.Source = "eastmoney"
	row.Close = "122"
	row.Volume = 15
	if err := s.minutes.SaveMinutes(ctx, []model.MinuteKLine{row}); err != nil {
		t.Fatal(err)
	}
	pull()
	var after model.MinuteKLine
	if err := db.First(&after).Error; err != nil || after.Volume != 15 || after.Close != "122" || after.High == nil || *after.High != "123" {
		t.Fatalf("%+v %v", after, err)
	}
}

func TestMinuteLive(t *testing.T) {
	if os.Getenv("TEST_MINUTE_LIVE") != "1" {
		t.Skip("set TEST_MINUTE_LIVE=1 to test public minute data")
	}
	s, _ := testService(t)
	for _, symbol := range []string{"SH.600519", "HK.00700", "US.AAPL"} {
		result := s.syncMinutes(t.Context(), symbol, time.Time{}, time.Now(), 5)
		if result.Err != nil || result.Count == 0 {
			t.Errorf("%+v", result)
			continue
		}
		t.Logf("%s %d %v %v", symbol, result.Count, result.First, result.Last)
	}
}
