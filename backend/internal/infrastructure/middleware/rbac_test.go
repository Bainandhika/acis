package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Bainandhika/acis/backend/internal/shared/httputil"
)

func TestRequireRole(t *testing.T) {
	tests := []struct {
		name           string
		contextRole    string
		setRole        bool
		allowedRoles   []string
		expectedStatus int
	}{
		{
			name:           "Admin allowed on admin route",
			contextRole:    "admin",
			setRole:        true,
			allowedRoles:   []string{"admin"},
			expectedStatus: http.StatusOK,
		},
		{
			name:           "Member forbidden on admin route",
			contextRole:    "member",
			setRole:        true,
			allowedRoles:   []string{"admin"},
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "Role missing in context",
			setRole:        false,
			allowedRoles:   []string{"admin"},
			expectedStatus: http.StatusForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := RequireRole(tt.allowedRoles...)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("success"))
			}))

			req := httptest.NewRequest(http.MethodGet, "/protected", nil)
			if tt.setRole {
				req = req.WithContext(httputil.WithUserRole(req.Context(), tt.contextRole))
			}

			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)

			if w.Code != tt.expectedStatus {
				t.Errorf("Expected status %d, got %d", tt.expectedStatus, w.Code)
			}
		})
	}
}
