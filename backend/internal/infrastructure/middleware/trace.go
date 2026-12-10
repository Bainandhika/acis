package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/Bainandhika/acis/backend/internal/shared/httputil"
	"github.com/google/uuid"
)

const TraceIDKey = "X-Transaction-ID"

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

// TraceIDFromContext extracts the request transaction trace ID if present.
func TraceIDFromContext(ctx context.Context) string {
	if tid, ok := ctx.Value(TraceIDKey).(string); ok {
		return tid
	}
	return ""
}

// TraceID generates or propagates X-Transaction-ID and logs structured request telemetry.
func TraceID() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			startTime := time.Now()

			traceID := r.Header.Get(TraceIDKey)
			if traceID == "" {
				traceID = uuid.NewString()
			}

			w.Header().Set(TraceIDKey, traceID)

			ctx := context.WithValue(r.Context(), TraceIDKey, traceID)
			r = r.WithContext(ctx)

			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)

			if r.URL.Path != "/metrics" {
				slog.Info("HTTP Request Completed",
					slog.String("trace_id", traceID),
					slog.String("method", r.Method),
					slog.String("path", r.URL.Path),
					slog.String("client_ip", httputil.ClientIP(r)),
					slog.Int("status_code", rec.status),
					slog.Int64("latency_ms", time.Since(startTime).Milliseconds()),
				)
			}
		})
	}
}
