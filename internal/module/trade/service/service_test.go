package service

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"github.com/samber/do/v2"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/51open-net/tradenest/internal/module/trade"
	"github.com/51open-net/tradenest/internal/module/trade/model"
	"github.com/51open-net/tradenest/pkg/db"
)

func sampleDetails() model.Details {
	return model.Details{
		Symbol: " 600519 ", Action: model.ActionBuy, Price: " 123.4567 ", Quantity: 100,
		TradedAt: time.Date(2026, 1, 6, 10, 30, 0, 0, time.Local),
	}
}

func TestInvalidTrade(t *testing.T) {
	s := &Service{}
	for _, tc := range []struct {
		name   string
		change func(*model.Details)
	}{
		{"empty symbol", func(d *model.Details) { d.Symbol = " " }},
		{"long symbol", func(d *model.Details) { d.Symbol = strings.Repeat("a", 65) }},
		{"action", func(d *model.Details) { d.Action = "other" }},
		{"zero price", func(d *model.Details) { d.Price = "00.0000" }},
		{"negative price", func(d *model.Details) { d.Price = "-1" }},
		{"exponent", func(d *model.Details) { d.Price = "1e3" }},
		{"precision", func(d *model.Details) { d.Price = "0.00001" }},
		{"overflow", func(d *model.Details) { d.Price = "10000000000000000" }},
		{"quantity", func(d *model.Details) { d.Quantity = 0 }},
		{"strategy", func(d *model.Details) { d.Strategy = strings.Repeat("a", 129) }},
		{"note", func(d *model.Details) { d.Note = strings.Repeat("x", 65536) }},
		{"time", func(d *model.Details) { d.TradedAt = time.Time{} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := sampleDetails()
			tc.change(&d)
			if _, err := s.Create(t.Context(), 7, d); !errors.Is(err, trade.ErrInvalidTrade) {
				t.Fatalf("Create error = %v", err)
			}
			if err := s.Update(t.Context(), 7, 42, d); !errors.Is(err, trade.ErrInvalidTrade) {
				t.Fatalf("Update error = %v", err)
			}
		})
	}
}

func TestUserAndContextValidation(t *testing.T) {
	s := &Service{}
	if _, err := s.List(t.Context(), 0, trade.ListOptions{}); !errors.Is(err, trade.ErrInvalidTrade) {
		t.Fatalf("invalid user: %v", err)
	}
	if err := s.Delete(t.Context(), 7, 0); !errors.Is(err, trade.ErrInvalidTrade) {
		t.Fatalf("invalid ID: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Create(ctx, 7, sampleDetails()); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled create: %v", err)
	}
}

func TestTradeQueries(t *testing.T) {
	var output bytes.Buffer
	conn, err := gorm.Open(mysql.New(mysql.Config{SkipInitializeWithVersion: true}), &gorm.Config{
		DryRun: true, DisableAutomaticPing: true, SkipDefaultTransaction: true,
		Logger: logger.New(log.New(&output, "", 0), logger.Config{LogLevel: logger.Info}),
	})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := conn.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	i := do.New()
	defer i.Shutdown()
	do.ProvideValue(i, conn)
	s, err := New(i)
	if err != nil {
		t.Fatal(err)
	}
	checkSQL := func(parts ...string) {
		t.Helper()
		query := strings.ReplaceAll(output.String(), "`", "")
		// An unchanged update may trigger a second query to check ownership.
		if strings.Contains(query, "UPDATE trade_records") {
			query, _, _ = strings.Cut(query, "SELECT ")
		}
		for _, part := range parts {
			if !strings.Contains(query, part) {
				t.Fatalf("missing %q in %q", part, query)
			}
		}
		output.Reset()
	}
	ctx := t.Context()
	d := sampleDetails()
	for _, action := range []model.Action{model.ActionBuy, model.ActionSell, model.ActionAdd, model.ActionReduce} {
		d.Action = action
		record, err := s.Create(ctx, 7, d)
		if err != nil {
			t.Fatal(err)
		}
		if record.UserID != 7 || record.Symbol != "600519" || record.Price != "123.4567" || record.Action != action {
			t.Fatalf("unexpected record: %+v", record)
		}
		checkSQL("INSERT INTO trade_records", "user_id", "traded_at", "123.4567")
	}
	_, err = s.List(ctx, 7, trade.ListOptions{Symbol: d.Symbol, Action: d.Action, Page: 3, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	checkSQL("WHERE user_id = 7 AND symbol = '600519' AND action = 'reduce'", "ORDER BY traded_at DESC,id DESC LIMIT 10 OFFSET 20")
	if _, err := s.List(ctx, 7, trade.ListOptions{}); err != nil {
		t.Fatal(err)
	}
	checkSQL("WHERE user_id = 7 ORDER BY", "LIMIT 15")
	const scope = "WHERE id = 42 AND user_id = 7"
	if _, err := s.Get(ctx, 7, 42); err != nil {
		t.Fatal(err)
	}
	checkSQL("SELECT * FROM trade_records " + scope)
	if err := s.Update(ctx, 7, 42, d); err != nil {
		t.Fatal(err)
	}
	checkSQL("UPDATE trade_records SET", "note=''", "strategy=''", scope)
	if err := s.Delete(ctx, 7, 42); !errors.Is(err, trade.ErrNotFound) {
		t.Fatalf("delete with no affected rows: %v", err)
	}
	checkSQL("DELETE FROM trade_records " + scope)
}

func TestUnchangedUpdate(t *testing.T) {
	ctx := t.Context()
	filter := &model.TradeFilter{UserID: db.Eq[int64](7), ID: db.Eq[int64](42)}
	for _, tc := range []struct{ lookup, want error }{
		{nil, nil},
		{gorm.ErrRecordNotFound, trade.ErrNotFound},
		{context.DeadlineExceeded, context.DeadlineExceeded},
	} {
		trades := trade.NewMockTradeDAO(gomock.NewController(t))
		gomock.InOrder(
			trades.EXPECT().Update(ctx, filter, gomock.Any()).Return(int64(0), nil),
			trades.EXPECT().FindOne(ctx, filter).Return(&model.Trade{}, tc.lookup),
		)
		s := &Service{trades: trades}
		if err := s.Update(ctx, 7, 42, sampleDetails()); !errors.Is(err, tc.want) {
			t.Errorf("lookup %v: Update error = %v, want %v", tc.lookup, err, tc.want)
		}
	}
}
