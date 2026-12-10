package notificationcenter_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Bainandhika/acis/backend/internal/domain/notificationcenter"
	notificationv1 "github.com/Bainandhika/acis/backend/internal/pb/notificationv1"
	"github.com/Bainandhika/acis/backend/internal/shared/httputil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type mockStore struct {
	items       []notificationcenter.Notification
	unread      int64
	markedCount int64
}

func (m *mockStore) SaveFromEvent(ctx context.Context, n notificationcenter.Notification) (bool, error) {
	m.items = append(m.items, n)
	m.unread++
	return true, nil
}

func (m *mockStore) ListByFamily(ctx context.Context, familyID string, limit int) ([]notificationcenter.Notification, int64, error) {
	return m.items, m.unread, nil
}

func (m *mockStore) MarkAllRead(ctx context.Context, familyID string) (int64, error) {
	m.markedCount = m.unread
	m.unread = 0
	return m.markedCount, nil
}

func TestNotificationGRPC_SecretAndRoundTrip(t *testing.T) {
	lis := bufconn.Listen(1024 * 1024)
	store := &mockStore{
		unread: 1,
		items: []notificationcenter.Notification{
			{
				ID:        "n1",
				EventID:   "e1",
				FamilyID:  "fam-1",
				EventType: "wallet.low_balance",
				Title:     "Saldo Dompet Rendah",
				Message:   "Saldo di bawah batas minimum",
				IsRead:    false,
				CreatedAt: time.Now().UTC(),
			},
		},
	}

	srv := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			notificationcenter.TraceUnaryInterceptor(),
			notificationcenter.InternalSecretUnaryInterceptor("super-secret"),
		),
	)
	notificationv1.RegisterNotificationServiceServer(srv, notificationcenter.NewGRPCServer(store))
	go func() { _ = srv.Serve(lis) }()
	defer func() {
		srv.Stop()
		_ = lis.Close()
	}()

	dialer := grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
		return lis.DialContext(ctx)
	})

	t.Run("Rejects invalid internal secret", func(t *testing.T) {
		badClient, err := notificationcenter.NewGRPCClient("passthrough:///bufnet", "wrong-secret", dialer)
		require.NoError(t, err)
		defer func() { _ = badClient.Close() }()

		_, err = badClient.ListNotifications(context.Background(), "fam-1", 10)
		require.Error(t, err)
		assert.Equal(t, codes.Unauthenticated, status.Code(err))
	})

	t.Run("Lists and marks notifications read with valid secret", func(t *testing.T) {
		client, err := notificationcenter.NewGRPCClient("passthrough:///bufnet", "super-secret", dialer)
		require.NoError(t, err)
		defer func() { _ = client.Close() }()

		listResp, err := client.ListNotifications(context.Background(), "fam-1", 10)
		require.NoError(t, err)
		require.Len(t, listResp.GetItems(), 1)
		assert.Equal(t, int64(1), listResp.GetUnreadCount())
		assert.Equal(t, "Saldo Dompet Rendah", listResp.GetItems()[0].GetTitle())

		markResp, err := client.MarkAllRead(context.Background(), "fam-1")
		require.NoError(t, err)
		assert.Equal(t, int64(1), markResp.GetMarkedCount())
	})
}

type failingGRPCClient struct{}

func (f *failingGRPCClient) ListNotifications(ctx context.Context, familyID string, limit int32) (*notificationv1.ListNotificationsResponse, error) {
	return nil, errors.New("worker unavailable")
}

func (f *failingGRPCClient) MarkAllRead(ctx context.Context, familyID string) (*notificationv1.MarkAllReadResponse, error) {
	return nil, errors.New("worker unavailable")
}

func TestHTTPHandler_FailOpenOnWorkerOutage(t *testing.T) {
	h := notificationcenter.NewHTTPHandler(&failingGRPCClient{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/notifications", nil)
	req = req.WithContext(httputil.WithFamilyID(req.Context(), "fam-1"))
	w := httptest.NewRecorder()

	h.List(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, true, body["degraded"])
	assert.Equal(t, float64(0), body["unread_count"])
}
