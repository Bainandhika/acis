package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/Bainandhika/acis/backend/internal/shared/httputil"
)

// RecoveryMiddleware catches panics in downstream handlers, logs stack traces, and returns 500 JSON.
func RecoveryMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					slog.Error("HTTP handler panic recovered",
						slog.Any("panic", rec),
						slog.String("method", r.Method),
						slog.String("path", r.URL.Path),
						slog.String("stack", string(debug.Stack())),
					)
					httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
