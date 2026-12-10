package notificationcenter

import (
	"context"
	"time"

	notificationv1 "github.com/Bainandhika/acis/backend/internal/pb/notificationv1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GRPCServer serves worker-owned notification queries over gRPC.
type GRPCServer struct {
	notificationv1.UnimplementedNotificationServiceServer
	store Store
}

func NewGRPCServer(store Store) *GRPCServer {
	return &GRPCServer{store: store}
}

func (s *GRPCServer) ListNotifications(ctx context.Context, req *notificationv1.ListNotificationsRequest) (*notificationv1.ListNotificationsResponse, error) {
	if req.GetFamilyId() == "" {
		return nil, status.Error(codes.InvalidArgument, "family_id is required")
	}

	items, unread, err := s.store.ListByFamily(ctx, req.GetFamilyId(), int(req.GetLimit()))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list notifications: %v", err)
	}

	pbItems := make([]*notificationv1.NotificationItem, 0, len(items))
	for _, it := range items {
		pbItems = append(pbItems, &notificationv1.NotificationItem{
			Id:        it.ID,
			EventId:   it.EventID,
			FamilyId:  it.FamilyID,
			EventType: it.EventType,
			Title:     it.Title,
			Message:   it.Message,
			IsRead:    it.IsRead,
			CreatedAt: it.CreatedAt.UTC().Format(time.RFC3339),
		})
	}

	return &notificationv1.ListNotificationsResponse{
		Items:       pbItems,
		UnreadCount: unread,
	}, nil
}

func (s *GRPCServer) MarkAllRead(ctx context.Context, req *notificationv1.MarkAllReadRequest) (*notificationv1.MarkAllReadResponse, error) {
	if req.GetFamilyId() == "" {
		return nil, status.Error(codes.InvalidArgument, "family_id is required")
	}

	marked, err := s.store.MarkAllRead(ctx, req.GetFamilyId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to mark notifications read: %v", err)
	}

	return &notificationv1.MarkAllReadResponse{
		MarkedCount: marked,
	}, nil
}
