package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/samber/do/v2"

	"github.com/51open-net/tradenest/internal/config"
	tradeservice "github.com/51open-net/tradenest/internal/module/trade/service"
	userservice "github.com/51open-net/tradenest/internal/module/user/service"
	"github.com/51open-net/tradenest/internal/server"
)

type BuildInfo struct {
	Version   string
	BuildTime string
	GitCommit string
}

type App struct {
	server   *server.Group
	injector do.Injector
}

func New(cfg config.Config, _ BuildInfo, logger *slog.Logger) (app *App, err error) {
	injector := do.New()
	defer func() {
		if err != nil {
			injector.Shutdown()
			return
		}
	}()

	cfg.Init(injector)
	err = cfg.CheckReady(injector)
	if err != nil {
		return
	}

	// service 注册
	do.Provide(injector, userservice.New)
	do.Provide(injector, tradeservice.New)

	handler, err := server.Route(injector, logger.With("server", "admin"))
	if err != nil {
		return nil, err
	}
	app = &App{
		injector: injector,
		server: server.NewGroup([]server.Endpoint{
			{Name: "admin", Addr: cfg.Admin.Addr(), Handler: handler},
		}, cfg.Server.ShutdownTimeout, logger),
	}
	return
}

func (a *App) Run(ctx context.Context) error {
	runErr := a.server.Run(ctx)
	shutdownReport := a.injector.Shutdown()
	if len(shutdownReport.Errors) == 0 {
		return runErr
	}
	return errors.Join(runErr, shutdownReport)
}
