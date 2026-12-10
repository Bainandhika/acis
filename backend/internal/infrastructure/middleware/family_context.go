package middleware

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Bainandhika/acis/backend/internal/infrastructure/database"
	"github.com/Bainandhika/acis/backend/internal/shared/cache"
	"github.com/Bainandhika/acis/backend/internal/shared/httputil"
	"github.com/jmoiron/sqlx"
)

const memberCtxCacheTTL = 10 * time.Minute

type cachedMemberContext struct {
	FamilyID string `json:"family_id"`
	Role     string `json:"role"`
}

// MemberContextCacheKey returns the Redis key used to cache a user's active family & role.
func MemberContextCacheKey(userID string) string {
	return fmt.Sprintf("cache:member_ctx:%s", userID)
}

// FamilyContextMiddleware resolves family_id and role using fail-open Redis Cache-Aside
// backed by RLS-enforced PostgreSQL queries, and injects them into r.Context().
func FamilyContextMiddleware(db *database.AppDB, rc *cache.RedisCache) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authInfo, ok := database.UserAuthFromContext(r.Context())
			if !ok || authInfo.UserID == "" {
				httputil.WriteError(w, http.StatusUnauthorized, "authentication required")
				return
			}

			cacheKey := MemberContextCacheKey(authInfo.UserID)
			var memberCtx cachedMemberContext
			if rc != nil && rc.GetJSON(r.Context(), "member_ctx", cacheKey, &memberCtx) && memberCtx.FamilyID != "" {
				ctx := httputil.WithFamilyID(r.Context(), memberCtx.FamilyID)
				ctx = httputil.WithUserRole(ctx, memberCtx.Role)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			err := db.WithUserContext(r.Context(), func(tx *sqlx.Tx) error {
				query := `SELECT family_id, role FROM family_members WHERE user_id = $1 LIMIT 1`
				return tx.QueryRowContext(r.Context(), query, authInfo.UserID).Scan(&memberCtx.FamilyID, &memberCtx.Role)
			})
			if errors.Is(err, sql.ErrNoRows) {
				httputil.WriteError(w, http.StatusForbidden, "user must join a family first")
				return
			}
			if err != nil {
				httputil.WriteError(w, http.StatusInternalServerError, "failed to resolve family context")
				return
			}

			if rc != nil {
				rc.SetJSON(r.Context(), "member_ctx", cacheKey, memberCtx, memberCtxCacheTTL)
			}

			ctx := httputil.WithFamilyID(r.Context(), memberCtx.FamilyID)
			ctx = httputil.WithUserRole(ctx, memberCtx.Role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
