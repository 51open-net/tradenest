package server

import (
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/samber/do/v2"

	"github.com/51open-net/tradenest/internal/config"
	"github.com/51open-net/tradenest/internal/module/trade"
	"github.com/51open-net/tradenest/internal/module/trade/model"
	"github.com/51open-net/tradenest/internal/module/user"
	"github.com/51open-net/tradenest/pkg/gen/trade/v1/tradev1connect"
)

func TestTradeRoutes(t *testing.T) {
	ctrl := gomock.NewController(t)
	users := user.NewMockService(ctrl)
	trades := trade.NewMockService(ctrl)
	i := do.New()
	defer i.Shutdown()
	do.ProvideValue(i, config.Config{})
	do.ProvideValue[user.Service](i, users)
	do.ProvideValue[trade.Service](i, trades)
	handler, err := Route(i, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	post := func(path, body string, authenticated bool, code int, want string) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if authenticated {
			r.AddCookie(&http.Cookie{Name: "tradenest_session", Value: "session"})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != code || !strings.Contains(w.Body.String(), want) {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
	const upload = tradev1connect.TradeServiceImportTradesProcedure
	const list = tradev1connect.TradeServiceListTradesProcedure
	post(upload, "{}", false, 401, "unauthenticated")
	post(list, "{}", false, 401, "unauthenticated")

	session := user.Session{}
	session.User.ID = 7
	users.EXPECT().Current(gomock.Any(), "session").Return(session, nil).Times(3)
	file := []byte("sample")
	row := &model.Trade{Source: "futu", Details: model.Details{Symbol: "01234"}}
	for _, confirm := range []bool{false, true} {
		result := trade.ImportResult{Eligible: 1}
		want := "01234"
		if confirm {
			result.Imported = 1
			want = "imported"
		} else {
			result.Preview = []*model.Trade{row}
		}
		trades.EXPECT().Import(gomock.Any(), int64(7), "futu", file, confirm).Return(result, nil)
		body := fmt.Sprintf("{\"source\":\"futu\",\"file\":%q,\"confirm\":%t}", base64.StdEncoding.EncodeToString(file), confirm)
		post(upload, body, true, 200, want)
	}
	trades.EXPECT().List(gomock.Any(), int64(7), trade.ListOptions{Page: 1, PageSize: 20}).Return([]*model.Trade{row}, nil)
	post(list, "{\"page\":1}", true, 200, "01234")
}
