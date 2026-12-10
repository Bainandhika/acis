package notificationcenter

import (
	"context"
	"time"

	"github.com/Bainandhika/acis/backend/internal/infrastructure/metrics"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/middleware"
	notificationv1 "github.com/Bainandhika/acis/backend/internal/pb/notificationv1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// GRPCClient connects acis_api to acis_worker over internal gRPC.
type GRPCClient struct {
	conn   *grpc.ClientConn
	client notificationv1.NotificationServiceClient
	secret string
}

func NewGRPCClient(target, internalSecret string, extraDialOpts ...grpc.DialOption) (*GRPCClient, error) {
	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	}
	opts = append(opts, extraDialOpts...)

	conn, err := grpc.NewClient(target, opts...)
	if err != nil {
		return nil, err
	}

	return &GRPCClient{
		conn:   conn,
		client: notificationv1.NewNotificationServiceClient(conn),
		secret: internalSecret,
	}, nil
}

func (c *GRPCClient) withOutgoingMetadata(ctx context.Context) context.Context {
	pairs := []string{}
	if c.secret != "" {
		pairs = append(pairs, headerInternalSecret, c.secret)
	}
	if traceID := middleware.TraceIDFromContext(ctx); traceID != "" {
		pairs = append(pairs, headerTraceID, traceID)
	}
	if len(pairs) == 0 {
		return ctx
	}
	return metadata.NewOutgoingContext(ctx, metadata.Pairs(pairs...))
}

func (c *GRPCClient) ListNotifications(ctx context.Context, familyID string, limit int32) (*notificationv1.ListNotificationsResponse, error) {
	start := time.Now()
	const method = "/notification.v1.NotificationService/ListNotifications"

	callCtx, cancel := context.WithTimeout(c.withOutgoingMetadata(ctx), 2*time.Second)
	defer cancel()

	resp, err := c.client.ListNotifications(callCtx, &notificationv1.ListNotificationsRequest{
		FamilyId: familyID,
		Limit:    limit,
	})
	metrics.GRPCRequestsTotal.WithLabelValues("client", method, status.Code(err).String()).Inc()
	metrics.GRPCRequestDuration.WithLabelValues("client", method).Observe(time.Since(start).Seconds())
	return resp, err
}

func (c *GRPCClient) MarkAllRead(ctx context.Context, familyID string) (*notificationv1.MarkAllReadResponse, error) {
	start := time.Now()
	const method = "/notification.v1.NotificationService/MarkAllRead"

	callCtx, cancel := context.WithTimeout(c.withOutgoingMetadata(ctx), 2*time.Second)
	defer cancel()

	resp, err := c.client.MarkAllRead(callCtx, &notificationv1.MarkAllReadRequest{
		FamilyId: familyID,
	})
	metrics.GRPCRequestsTotal.WithLabelValues("client", method, status.Code(err).String()).Inc()
	metrics.GRPCRequestDuration.WithLabelValues("client", method).Observe(time.Since(start).Seconds())
	return resp, err
}

func (c *GRPCClient) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}
