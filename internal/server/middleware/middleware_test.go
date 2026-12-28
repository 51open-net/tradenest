package middleware

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWrap(t *testing.T) {
	for _, tt := range []struct {
		name    string
		status  int
		message string
	}{
		{"success", http.StatusNoContent, "request completed"},
		{"panic", http.StatusInternalServerError, "request panic"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var logs strings.Builder
			logger := slog.New(slog.NewTextHandler(&logs, nil))
			handler := Wrap(logger, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tt.name == "panic" {
					panic("internal detail")
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/test", nil))
			if response.Code != tt.status || strings.Contains(response.Body.String(), "internal detail") {
				t.Fatalf("response = %d %q", response.Code, response.Body.String())
			}
			if !strings.Contains(logs.String(), tt.message) {
				t.Errorf("missing %q in logs: %s", tt.message, logs.String())
			}
			for _, header := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy"} {
				if response.Header().Get(header) == "" {
					t.Errorf("missing %s", header)
				}
			}
		})
	}
}
