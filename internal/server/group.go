package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"
)

// Endpoint binds a named HTTP handler to its own listening address.
type Endpoint struct {
	Name    string
	Addr    string
	Handler http.Handler
}

type Group struct {
	endpoints       []Endpoint
	shutdownTimeout time.Duration
	logger          *slog.Logger
}

func NewGroup(endpoints []Endpoint, shutdownTimeout time.Duration, logger *slog.Logger) *Group {
	return &Group{endpoints: slices.Clone(endpoints), shutdownTimeout: shutdownTimeout, logger: logger}
}

func (g *Group) Run(ctx context.Context) error {
	listeners, err := g.listen(ctx)
	if err != nil {
		return err
	}
	return g.serve(ctx, listeners)
}

func (g *Group) listen(ctx context.Context) ([]net.Listener, error) {
	if len(g.endpoints) == 0 {
		return nil, errors.New("at least one server endpoint is required")
	}
	var lc net.ListenConfig
	listeners := make([]net.Listener, 0, len(g.endpoints))
	for _, endpoint := range g.endpoints {
		listener, err := lc.Listen(ctx, "tcp", endpoint.Addr)
		if err != nil {
			for _, opened := range listeners {
				_ = opened.Close()
			}
			return nil, fmt.Errorf("listen %s on %s: %w", endpoint.Name, endpoint.Addr, err)
		}
		listeners = append(listeners, listener)
	}
	return listeners, nil
}

func (g *Group) serve(ctx context.Context, listeners []net.Listener) error {
	servers := make([]*http.Server, len(g.endpoints))
	results := make(chan error, len(servers))
	for i, endpoint := range g.endpoints {
		srv := &http.Server{
			Addr:              endpoint.Addr,
			Handler:           endpoint.Handler,
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       2 * time.Minute,
		}
		servers[i] = srv
		listener := listeners[i]
		g.logger.Info("server started", "name", endpoint.Name, "addr", listener.Addr().String())
		go func() {
			err := srv.Serve(listener)
			if errors.Is(err, http.ErrServerClosed) {
				err = nil
			} else if err != nil {
				err = fmt.Errorf("serve %s: %w", endpoint.Name, err)
			}
			results <- err
		}()
	}

	var runErr error
	remaining := len(servers)
	select {
	case <-ctx.Done():
	case runErr = <-results:
		remaining--
		if runErr == nil {
			runErr = errors.New("server stopped unexpectedly")
		}
	}

	runErr = errors.Join(runErr, g.shutdown(servers))
	for range remaining {
		runErr = errors.Join(runErr, <-results)
	}
	return runErr
}

func (g *Group) shutdown(servers []*http.Server) error {
	ctx, cancel := context.WithTimeout(context.Background(), g.shutdownTimeout)
	defer cancel()
	var wg sync.WaitGroup
	errs := make([]error, len(servers))
	for i, srv := range servers {
		wg.Go(func() {
			name := g.endpoints[i].Name
			g.logger.Info("server stopping", "name", name)
			if err := srv.Shutdown(ctx); err != nil {
				_ = srv.Close()
				errs[i] = fmt.Errorf("shutdown %s: %w", name, err)
			}
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}
