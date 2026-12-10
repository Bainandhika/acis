package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/Bainandhika/acis/backend/internal/infrastructure/metrics"
)

// MetricsMiddleware records Prometheus RED metrics keyed by Go 1.22+ ServeMux r.Pattern
// to avoid high-cardinality label explosion on path parameters.
func MetricsMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

			next.ServeHTTP(rec, r)

			route := r.Pattern
			if route == "" {
				route = r.URL.Path
			}
			// Skip scraping noise on /metrics itself
			if r.URL.Path == "/metrics" {
				return
			}

			metrics.HTTPRequestsTotal.WithLabelValues(r.Method, route, strconv.Itoa(rec.status)).Inc()
			metrics.HTTPRequestDuration.WithLabelValues(r.Method, route).Observe(time.Since(start).Seconds())
		})
	}
}
