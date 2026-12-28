package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestGroupEndpoints(t *testing.T) {
	for _, unexpected := range []bool{false, true} {
		name := "cancel"
		if unexpected {
			name = "listener failure"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			var endpoints []Endpoint
			for _, name := range []string{"admin", "other"} {
				endpoints = append(endpoints, Endpoint{
					Name: name, Addr: "127.0.0.1:0",
					Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
						_, _ = io.WriteString(w, name)
					}),
				})
			}
			group := NewGroup(endpoints, time.Second, slog.Default())
			listeners, err := group.listen(ctx)
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- group.serve(ctx, listeners) }()
			client := &http.Client{Timeout: 2 * time.Second}
			for i, listener := range listeners {
				resp, err := client.Get("http://" + listener.Addr().String())
				if err != nil {
					t.Fatal(err)
				}
				body, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				if err != nil || string(body) != endpoints[i].Name {
					t.Fatalf("endpoint %s returned %q, err = %v", endpoints[i].Name, body, err)
				}
			}
			if unexpected {
				if err := listeners[1].Close(); err != nil {
					t.Fatal(err)
				}
			} else {
				cancel()
			}
			select {
			case err := <-done:
				if unexpected {
					if !errors.Is(err, net.ErrClosed) || !strings.Contains(err.Error(), "serve other") {
						t.Fatalf("expected other listener failure, got %v", err)
					}
				} else if err != nil {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("group did not stop")
			}
			for _, listener := range listeners {
				if err := listener.Close(); !errors.Is(err, net.ErrClosed) {
					t.Errorf("listener %s was not closed, Close() = %v", listener.Addr(), err)
				}
			}
		})
	}
}

func TestGroupListenFailure(t *testing.T) {
	group := NewGroup([]Endpoint{
		{Name: "admin", Addr: "127.0.0.1:0"},
		{Name: "other", Addr: "invalid"},
	}, time.Second, slog.Default())
	if err := group.Run(t.Context()); err == nil || !strings.Contains(err.Error(), "listen other") {
		t.Fatalf("Run() error = %v, want listen other", err)
	}
}

func TestGroupShutdownTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	group := NewGroup([]Endpoint{{
		Name: "admin", Addr: "127.0.0.1:0",
		Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			cancel()
			<-r.Context().Done()
		}),
	}}, 25*time.Millisecond, slog.Default())
	listeners, err := group.listen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- group.serve(ctx, listeners) }()
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + listeners[0].Addr().String())
	if err == nil {
		resp.Body.Close()
		t.Fatal("expected forced connection close")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("client timed out before server closed the connection: %v", err)
	}
	if err := <-done; !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "shutdown admin") {
		t.Fatalf("shutdown error = %v, want admin shutdown timeout", err)
	}
}
