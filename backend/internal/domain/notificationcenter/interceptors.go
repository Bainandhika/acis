package notificationcenter

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"time"

	"github.com/Bainandhika/acis/backend/internal/infrastructure/metrics"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/middleware"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	headerInternalSecret = "x-internal-secret"
	headerTraceID        = "x-transaction-id"
)

// InternalSecretUnaryInterceptor validates service-to-service callers via constant-time secret comparison.
func InternalSecretUnaryInterceptor(secret string) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if secret == "" {
			return handler(ctx, req)
		}
		md, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			return nil, status.Error(codes.Unauthenticated, "missing gRPC metadata")
		}
		vals := md.Get(headerInternalSecret)
		if len(vals) == 0 || subtle.ConstantTimeCompare([]byte(vals[0]), []byte(secret)) != 1 {
			return nil, status.Error(codes.Unauthenticated, "invalid internal secret")
		}
		return handler(ctx, req)
	}
}

// TraceUnaryInterceptor propagates x-transaction-id and records Prometheus gRPC server RED metrics.
func TraceUnaryInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		traceID := ""
		if md, ok := metadata.FromIncomingContext(ctx); ok {
			if vals := md.Get(headerTraceID); len(vals) > 0 {
				traceID = vals[0]
			}
		}
		if traceID == "" {
			traceID = uuid.NewString()
		}
		ctx = context.WithValue(ctx, middleware.TraceIDKey, traceID)

		resp, err := handler(ctx, req)
		code := status.Code(err).String()
		metrics.GRPCRequestsTotal.WithLabelValues("server", info.FullMethod, code).Inc()
		metrics.GRPCRequestDuration.WithLabelValues("server", info.FullMethod).Observe(time.Since(start).Seconds())

		slog.Info("gRPC Request Completed",
			slog.String("trace_id", traceID),
			slog.String("method", info.FullMethod),
			slog.String("code", code),
			slog.Int64("latency_ms", time.Since(start).Milliseconds()),
		)
		return resp, err
	}
}
