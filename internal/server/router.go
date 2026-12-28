package server

import (
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strings"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/samber/do/v2"

	"github.com/51open-net/tradenest/internal/config"
	"github.com/51open-net/tradenest/internal/module/market"
	"github.com/51open-net/tradenest/internal/module/trade"
	"github.com/51open-net/tradenest/internal/module/user"
	"github.com/51open-net/tradenest/internal/server/middleware"
	transportv1 "github.com/51open-net/tradenest/internal/transport/v1"
	"github.com/51open-net/tradenest/pkg/gen/auth/v1/authv1connect"
	"github.com/51open-net/tradenest/pkg/gen/market/v1/marketv1connect"
	"github.com/51open-net/tradenest/pkg/gen/trade/v1/tradev1connect"
)

func Route(i do.Injector, logger *slog.Logger) (http.Handler, error) {
	cfg := do.MustInvoke[config.Config](i)
	userService := do.MustInvoke[user.Service](i)

	web, err := newWebHandler(cfg.Web.StaticDir)
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})

	if web != nil {
		mux.Handle("/", web)
	}

	connectServer := connect.NewServer()
	authv1connect.RegisterAuthServiceHandler(connectServer, transportv1.NewAuthService(userService))
	marketv1connect.RegisterMarketServiceHandler(connectServer, transportv1.NewMarketService(userService, do.MustInvoke[market.Service](i)))
	tradev1connect.RegisterTradeServiceHandler(connectServer, transportv1.NewTradeService(userService, do.MustInvoke[trade.Service](i)))
	connecthttp.Mount(mux, connectServer)

	return middleware.Wrap(logger, mux), nil
}

func newWebHandler(directory string) (http.Handler, error) {
	directory = strings.TrimSpace(directory)
	if directory == "" {
		return nil, nil
	}
	root := os.DirFS(directory)
	info, err := fs.Stat(root, "index.html")
	if err != nil {
		return nil, fmt.Errorf("open web index in %s: %w", directory, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("web index in %s is a directory", directory)
	}
	return &webHandler{root: root}, nil
}

type webHandler struct{ root fs.FS }

func (h *webHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}

	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "." {
		name = "index.html"
	}
	info, err := fs.Stat(h.root, name)
	if err != nil || info.IsDir() {
		if strings.HasPrefix(name, "assets/") {
			http.NotFound(w, r)
			return
		}
		name = "index.html"
	}
	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeFileFS(w, r, h.root, name)
}
