package dao_test

import (
	"testing"
	"time"

	"github.com/51open-net/tradenest/internal/module/market/dao"
	"github.com/51open-net/tradenest/internal/module/market/model"
)

func TestFollowRollsBackOnQuoteFailure(t *testing.T) {
	conn := testMarketDB(t)
	if err := conn.Exec("CREATE TRIGGER reject_quote BEFORE INSERT ON market_quotes BEGIN SELECT RAISE(ABORT, 'rejected'); END").Error; err != nil {
		t.Fatal(err)
	}
	watches := dao.NewWatchDao(conn)
	quote := model.Quote{Symbol: "US.AAPL", OpenTime: time.Unix(1800000000, 0).UTC()}
	if err := watches.Follow(t.Context(), 7, quote); err == nil {
		t.Fatal("expected quote insert to fail")
	}
	if symbols, err := watches.Symbols(t.Context(), 7); err != nil || len(symbols) != 0 {
		t.Fatalf("watch not rolled back: %v, %v", symbols, err)
	}
}
