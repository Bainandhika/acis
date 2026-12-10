package authentication

import (
	"errors"
	"net/http"

	"github.com/Bainandhika/acis/backend/internal/infrastructure/database"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/middleware"
	"github.com/Bainandhika/acis/backend/internal/shared/cache"
	"github.com/Bainandhika/acis/backend/internal/shared/httputil"
)

type AuthHandler struct {
	authService AuthService
	authMW      *middleware.SupabaseAuthMiddleware
	redisCache  *cache.RedisCache
}

func NewAuthHandler(authService AuthService, authMW *middleware.SupabaseAuthMiddleware, redisCache *cache.RedisCache) *AuthHandler {
	return &AuthHandler{
		authService: authService,
		authMW:      authMW,
		redisCache:  redisCache,
	}
}

// Provision provisions user profile on initial sign in.
func (h *AuthHandler) Provision(w http.ResponseWriter, r *http.Request) {
	info, ok := database.UserAuthFromContext(r.Context())
	if !ok || info.UserID == "" {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req ProvisionRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		if errors.Is(err, httputil.ErrPayloadTooLarge) {
			httputil.WriteError(w, http.StatusRequestEntityTooLarge, err.Error())
			return
		}
		req = ProvisionRequest{}
	}

	profile, err := h.authService.Provision(r.Context(), info.UserID, info.Email, req)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, profile)
}

// Me returns the current authenticated user's profile and family memberships.
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	info, ok := database.UserAuthFromContext(r.Context())
	if !ok || info.UserID == "" {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	profile, err := h.authService.GetMe(r.Context(), info.UserID, info.Email)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, profile)
}

// DemoSession mints a locally verified ES256 JWT and seeds demo family data when running in non-release dev mode.
func (h *AuthHandler) DemoSession(w http.ResponseWriter, r *http.Request) {
	if h.authMW == nil || !h.authMW.IsDevMode() {
		httputil.WriteError(w, http.StatusForbidden, "demo session disabled")
		return
	}

	var req DemoSessionRequest
	if err := httputil.DecodeJSON(r, &req); err != nil && !errors.Is(err, httputil.ErrEmptyBody) {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	userID, email, name, role, err := h.authService.SetupDemoSession(r.Context(), req.Role)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "failed to provision demo workspace")
		return
	}

	if h.redisCache != nil {
		h.redisCache.Delete(r.Context(), middleware.MemberContextCacheKey(userID))
	}

	token, err := h.authMW.MintDemoToken(userID, email)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "failed to mint demo JWT")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"access_token": token,
		"user": map[string]any{
			"id":    userID,
			"email": email,
			"name":  name,
			"role":  role,
		},
	})
}
