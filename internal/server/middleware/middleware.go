package middleware

import (
	"log/slog"
	"net/http"
)

// Wrap applies the shared HTTP middleware to a handler.
func Wrap(logger *slog.Logger, next http.Handler) http.Handler {
	return recoverPanic(logger, requestLogger(logger, securityHeaders(next)))
}
