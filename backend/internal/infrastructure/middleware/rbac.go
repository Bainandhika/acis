package middleware

import (
	"net/http"

	"github.com/Bainandhika/acis/backend/internal/shared/httputil"
)

// RequireRole verifies that the authenticated user's DB-resolved role matches allowedRoles.
func RequireRole(allowedRoles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userRole, ok := httputil.UserRoleFromContext(r.Context())
			if !ok {
				httputil.WriteError(w, http.StatusForbidden, "access denied: role missing")
				return
			}

			for _, allowed := range allowedRoles {
				if userRole == allowed {
					next.ServeHTTP(w, r)
					return
				}
			}

			httputil.WriteError(w, http.StatusForbidden, "insufficient permissions")
		})
	}
}
