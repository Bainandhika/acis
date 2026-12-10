package middleware_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Bainandhika/acis/backend/internal/infrastructure/database"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/middleware"
	"github.com/Bainandhika/acis/backend/internal/shared/httputil"
	"github.com/lestrrat-go/jwx/v2/jwa"
	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSupabaseAuthMiddleware(t *testing.T) {
	privKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	pubJWK, err := jwk.FromRaw(privKey.PublicKey)
	require.NoError(t, err)
	_ = pubJWK.Set(jwk.KeyIDKey, "test-key-id")
	_ = pubJWK.Set(jwk.AlgorithmKey, jwa.ES256)
	_ = pubJWK.Set(jwk.KeyUsageKey, "sig")

	privJWK, err := jwk.FromRaw(privKey)
	require.NoError(t, err)
	_ = privJWK.Set(jwk.KeyIDKey, "test-key-id")
	_ = privJWK.Set(jwk.AlgorithmKey, jwa.ES256)

	keySet := jwk.NewSet()
	_ = keySet.AddKey(pubJWK)

	jwksServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(keySet)
	}))
	defer jwksServer.Close()

	authMiddleware, err := middleware.NewSupabaseAuthMiddleware(context.Background(), jwksServer.URL)
	require.NoError(t, err)

	protected := authMiddleware.Handler()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info, ok := database.UserAuthFromContext(r.Context())
		require.True(t, ok)
		httputil.WriteJSON(w, http.StatusOK, map[string]string{
			"user_id": info.UserID,
			"email":   info.Email,
		})
	}))

	t.Run("Valid Token Returns 200 and Populates Claims", func(t *testing.T) {
		token, err := jwt.NewBuilder().
			Subject("user-uuid-123").
			Audience([]string{"authenticated"}).
			Expiration(time.Now().Add(1 * time.Hour)).
			IssuedAt(time.Now()).
			Claim("email", "test@example.com").
			Build()
		require.NoError(t, err)

		signed, err := jwt.Sign(token, jwt.WithKey(jwa.ES256, privJWK))
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+string(signed))
		w := httptest.NewRecorder()

		protected.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)

		var resp map[string]string
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "user-uuid-123", resp["user_id"])
		assert.Equal(t, "test@example.com", resp["email"])
	})

	t.Run("Expired Token Returns 401", func(t *testing.T) {
		token, err := jwt.NewBuilder().
			Subject("user-uuid-123").
			Audience([]string{"authenticated"}).
			Expiration(time.Now().Add(-1 * time.Hour)).
			IssuedAt(time.Now().Add(-2 * time.Hour)).
			Build()
		require.NoError(t, err)

		signed, err := jwt.Sign(token, jwt.WithKey(jwa.ES256, privJWK))
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+string(signed))
		w := httptest.NewRecorder()

		protected.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("Token Signed By Unknown Key Returns 401", func(t *testing.T) {
		otherKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		require.NoError(t, err)

		otherJWK, err := jwk.FromRaw(otherKey)
		require.NoError(t, err)
		_ = otherJWK.Set(jwk.KeyIDKey, "other-key-id")
		_ = otherJWK.Set(jwk.AlgorithmKey, jwa.ES256)

		token, err := jwt.NewBuilder().
			Subject("user-uuid-123").
			Audience([]string{"authenticated"}).
			Expiration(time.Now().Add(1 * time.Hour)).
			IssuedAt(time.Now()).
			Build()
		require.NoError(t, err)

		signed, err := jwt.Sign(token, jwt.WithKey(jwa.ES256, otherJWK))
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+string(signed))
		w := httptest.NewRecorder()

		protected.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("Missing Authorization Header Returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		w := httptest.NewRecorder()

		protected.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("Ephemeral Dev Mode Mints and Verifies ES256 Tokens", func(t *testing.T) {
		devAuth, err := middleware.NewEphemeralDevAuthMiddleware()
		require.NoError(t, err)
		assert.True(t, devAuth.IsDevMode())

		tokStr, err := devAuth.MintDemoToken("demo-user-1", "demo@acis.local")
		require.NoError(t, err)

		h := devAuth.Handler()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			info, ok := database.UserAuthFromContext(r.Context())
			require.True(t, ok)
			httputil.WriteJSON(w, http.StatusOK, map[string]string{"user_id": info.UserID})
		}))

		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+tokStr)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}
