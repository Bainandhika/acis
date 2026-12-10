package middleware

import (
	"net/http"

	"github.com/Bainandhika/acis/backend/internal/shared/cache"
	"github.com/Bainandhika/acis/backend/internal/shared/httputil"
)

// NativeRateLimitMiddleware limits requests per IP using in-memory token bucket.
func NativeRateLimitMiddleware(limiter *cache.TokenBucketLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := httputil.ClientIP(r)
			if !limiter.Allow(ip) {
				w.Header().Set("Retry-After", "60")
				httputil.WriteError(w, http.StatusTooManyRequests, "rate limit exceeded, please slow down")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
