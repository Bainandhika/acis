package middleware

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Bainandhika/acis/backend/internal/shared/cache"
	"github.com/Bainandhika/acis/backend/internal/shared/httputil"
)

func BenchmarkStdlibMiddlewareChain(b *testing.B) {
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer slog.SetDefault(prev)

	limiter := cache.NewTokenBucketLimiter(1_000_000, 1_000_000, 10*time.Minute)
	defer limiter.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	chain := httputil.Chain(
		mux,
		RecoveryMiddleware(),
		SecurityHeadersMiddleware(),
		CORSMiddleware([]string{"http://localhost:5173"}),
		NativeRateLimitMiddleware(limiter),
		RequestSizeLimiter(1<<20),
	)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	
	b.ReportAllocs()
	for b.Loop() {
		w := httptest.NewRecorder()
		chain.ServeHTTP(w, req)
	}
}
