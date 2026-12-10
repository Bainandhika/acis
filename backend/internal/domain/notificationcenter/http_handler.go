package notificationcenter

import (
	"context"
	"log/slog"
	"net/http"

	notificationv1 "github.com/Bainandhika/acis/backend/internal/pb/notificationv1"
	"github.com/Bainandhika/acis/backend/internal/shared/httputil"
)

// Client abstracts the gRPC NotificationService caller for HTTP handler testing.
type Client interface {
	ListNotifications(ctx context.Context, familyID string, limit int32) (*notificationv1.ListNotificationsResponse, error)
	MarkAllRead(ctx context.Context, familyID string) (*notificationv1.MarkAllReadResponse, error)
}

type NotificationDTO struct {
	ID        string `json:"id"`
	EventID   string `json:"event_id"`
	FamilyID  string `json:"family_id"`
	EventType string `json:"event_type"`
	Title     string `json:"title"`
	Message   string `json:"message"`
	IsRead    bool   `json:"is_read"`
	CreatedAt string `json:"created_at"`
}

type HTTPHandler struct {
	client Client
}

func NewHTTPHandler(client Client) *HTTPHandler {
	return &HTTPHandler{client: client}
}

// List returns recent family notifications via gRPC, failing open if acis_worker is unavailable.
func (h *HTTPHandler) List(w http.ResponseWriter, r *http.Request) {
	familyID, ok := httputil.FamilyIDFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusForbidden, "family context required")
		return
	}

	if h.client == nil {
		httputil.WriteJSON(w, http.StatusOK, map[string]any{
			"data":         []NotificationDTO{},
			"unread_count": 0,
			"degraded":     true,
		})
		return
	}

	resp, err := h.client.ListNotifications(r.Context(), familyID, 20)
	if err != nil {
		slog.Warn("gRPC ListNotifications failed, degrading gracefully (fail-open)",
			slog.String("family_id", familyID),
			slog.Any("error", err),
		)
		httputil.WriteJSON(w, http.StatusOK, map[string]any{
			"data":         []NotificationDTO{},
			"unread_count": 0,
			"degraded":     true,
		})
		return
	}

	dtos := make([]NotificationDTO, 0, len(resp.GetItems()))
	for _, it := range resp.GetItems() {
		dtos = append(dtos, NotificationDTO{
			ID:        it.GetId(),
			EventID:   it.GetEventId(),
			FamilyID:  it.GetFamilyId(),
			EventType: it.GetEventType(),
			Title:     it.GetTitle(),
			Message:   it.GetMessage(),
			IsRead:    it.GetIsRead(),
			CreatedAt: it.GetCreatedAt(),
		})
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"data":         dtos,
		"unread_count": resp.GetUnreadCount(),
		"degraded":     false,
	})
}

// MarkAllRead marks all notifications for the family as read via gRPC.
func (h *HTTPHandler) MarkAllRead(w http.ResponseWriter, r *http.Request) {
	familyID, ok := httputil.FamilyIDFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusForbidden, "family context required")
		return
	}

	if h.client == nil {
		httputil.WriteError(w, http.StatusServiceUnavailable, "notification worker unavailable")
		return
	}

	resp, err := h.client.MarkAllRead(r.Context(), familyID)
	if err != nil {
		httputil.WriteError(w, http.StatusServiceUnavailable, "failed to reach notification service")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"message":      "All notifications marked as read",
		"marked_count": resp.GetMarkedCount(),
	})
}
