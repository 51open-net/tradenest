package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"golang.org/x/text/encoding/unicode"

	"github.com/51open-net/tradenest/internal/module/trade"
	"github.com/51open-net/tradenest/internal/module/trade/model"
)

const futuHeader = "方向\t代码\t名称\t订单价格\t订单数量\t交易状态\t已成交\t下单时间\t市场\t币种\r\n"
const hkRow = "买入\t00123\t测试\t1,002.50\t2,000\t部分成交\t1,000\t2026-07-01 13:30:00(香港)\t港股\t港元\t\r\n"

func TestFutuImport(t *testing.T) {
	raw := futuHeader + hkRow + hkRow +
		"卖出\tABC\tSample\t7.5\t20\t全部成交\t20\t2026-07-01 09:30:00(美东)\t美股\t美元\t\r\n" +
		"卖出\tABC\tSample\t市价\t20\t已撤单\t0\t2026-07-02 09:30:00(美东)\t美股\t美元\t\r\n"
	file, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder().Bytes([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	dao := trade.NewMockTradeDAO(gomock.NewController(t))
	s := &Service{trades: dao}
	ctx := t.Context()
	preview, err := s.Import(ctx, 7, "futu", file, false)
	if err != nil || preview.Eligible != 3 || preview.Skipped != 1 || len(preview.Preview) != 3 || preview.Imported != 0 {
		t.Fatalf("preview = %+v, %v", preview, err)
	}
	hk, other, us := preview.Preview[0], preview.Preview[1], preview.Preview[2]
	if hk.Broker != model.FutuBroker || us.Broker != model.FutuBroker {
		t.Fatal("Futu broker missing")
	}
	if hk.UserID != 7 || hk.Symbol != "00123" || hk.Action != model.ActionBuy || hk.Quantity != 1000 || hk.Price != "1002.5000" || hk.Currency != "港元" || hk.TradedAt.UTC().Format(time.TimeOnly) != "05:30:00" {
		t.Fatalf("unexpected HK order: %+v", hk)
	}
	if *hk.ImportKey == *other.ImportKey {
		t.Fatal("identical orders in one export must remain distinct")
	}
	if us.Action != model.ActionSell || us.TimeZone != "America/New_York" || us.TradedAt.UTC().Format(time.TimeOnly) != "13:30:00" {
		t.Fatalf("unexpected US order: %+v", us)
	}
	for _, added := range []int64{3, 0} {
		dao.EXPECT().Record(ctx, preview.Preview).Return(added, nil)
		result, err := s.Import(ctx, 7, "futu", file, true)
		if err != nil || result.Imported != int(added) || result.Eligible != 3 || result.Skipped != 1 {
			t.Fatalf("import = %+v, %v", result, err)
		}
	}
}

func TestImportValidation(t *testing.T) {
	s := &Service{trades: trade.NewMockTradeDAO(gomock.NewController(t))}
	for _, tc := range []struct{ name, source, data string }{
		{"unknown source", "other", futuHeader + hkRow},
		{"empty", "futu", ""},
		{"header only", "futu", futuHeader},
		{"unknown format", "futu", "a,b,c\n1,2,3"},
		{"short row", "futu", futuHeader + "买入\t0123"},
		{"bad quantity", "futu", futuHeader + strings.Replace(hkRow, "1,000", "1.5", 1)},
		{"invalid time", "futu", futuHeader + strings.Replace(hkRow, "(香港)", "", 1)},
		{"malformed second row", "futu", futuHeader + hkRow + strings.Replace(hkRow, "1,002.50", "0.00", 1)},
		{"too large", "futu", strings.Repeat("x", maxImportBytes+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := s.Import(t.Context(), 7, tc.source, []byte(tc.data), true); !errors.Is(err, trade.ErrInvalidTrade) {
				t.Fatalf("expected validation error, got %v", err)
			}
		})
	}
}

func TestImportUTF8CSV(t *testing.T) {
	file := []byte("\ufeff方向,代码,名称,订单价格,交易状态,已成交,下单时间,市场,币种\n卖出,ABC,Stock,12.34,全部成交,20,2026-01-02 09:30:00(美东),美股,美元\n")
	result, err := (&Service{}).Import(t.Context(), 7, "futu", file, false)
	if err != nil || result.Eligible != 1 || result.Preview[0].TradedAt.UTC().Format(time.TimeOnly) != "14:30:00" {
		t.Fatalf("preview = %+v, %v", result, err)
	}
}
