package middleware

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Bainandhika/acis/backend/internal/infrastructure/database"
	"github.com/Bainandhika/acis/backend/internal/shared/httputil"
	"github.com/lestrrat-go/jwx/v2/jwa"
	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jwt"
)

type SupabaseAuthMiddleware struct {
	cache     *jwk.Cache
	jwksURL   string
	staticSet jwk.Set
	devPriv   jwk.Key
	devMode   bool
}

// NewSupabaseAuthMiddleware initializes JWKS-backed ES256 JWT validation.
func NewSupabaseAuthMiddleware(ctx context.Context, jwksURL string) (*SupabaseAuthMiddleware, error) {
	if strings.TrimSpace(jwksURL) == "" {
		return nil, errors.New("SUPABASE_JWKS_URL is required")
	}

	c := jwk.NewCache(ctx)
	if err := c.Register(jwksURL, jwk.WithMinRefreshInterval(15*time.Minute)); err != nil {
		return nil, fmt.Errorf("failed to register JWKS URL %s: %w", jwksURL, err)
	}

	if _, err := c.Refresh(ctx, jwksURL); err != nil {
		return nil, fmt.Errorf("failed to initial refresh JWKS from %s: %w", jwksURL, err)
	}

	return &SupabaseAuthMiddleware{
		cache:   c,
		jwksURL: jwksURL,
	}, nil
}

// NewEphemeralDevAuthMiddleware creates a self-contained in-memory ECDSA P-256 JWKS pair
// for local non-release environments when SUPABASE_JWKS_URL is not configured.
// All requests still undergo full ES256 signature verification and PostgreSQL RLS enforcement.
func NewEphemeralDevAuthMiddleware() (*SupabaseAuthMiddleware, error) {
	privKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("failed to generate ephemeral ES256 keypair: %w", err)
	}

	pubJWK, err := jwk.FromRaw(privKey.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("failed to build public JWK: %w", err)
	}
	_ = pubJWK.Set(jwk.KeyIDKey, "acis-local-dev-es256")
	_ = pubJWK.Set(jwk.AlgorithmKey, jwa.ES256)
	_ = pubJWK.Set(jwk.KeyUsageKey, "sig")

	privJWK, err := jwk.FromRaw(privKey)
	if err != nil {
		return nil, fmt.Errorf("failed to build private JWK: %w", err)
	}
	_ = privJWK.Set(jwk.KeyIDKey, "acis-local-dev-es256")
	_ = privJWK.Set(jwk.AlgorithmKey, jwa.ES256)

	set := jwk.NewSet()
	if err := set.AddKey(pubJWK); err != nil {
		return nil, err
	}

	slog.Warn("SUPABASE_JWKS_URL not set in non-release mode: using Ephemeral ES256 JWKS local demo auth")

	return &SupabaseAuthMiddleware{
		staticSet: set,
		devPriv:   privJWK,
		devMode:   true,
	}, nil
}

// IsDevMode reports whether the middleware is running with local ephemeral ES256 keys.
func (m *SupabaseAuthMiddleware) IsDevMode() bool {
	return m != nil && m.devMode
}

// MintDemoToken signs an ES256 JWT valid for 24h using the ephemeral local keypair.
func (m *SupabaseAuthMiddleware) MintDemoToken(userID, email string) (string, error) {
	if !m.devMode || m.devPriv == nil {
		return "", errors.New("demo token minting is only available in local dev auth mode")
	}

	tok, err := jwt.NewBuilder().
		Subject(userID).
		Audience([]string{"authenticated"}).
		IssuedAt(time.Now()).
		Expiration(time.Now().Add(24 * time.Hour)).
		Claim("email", email).
		Build()
	if err != nil {
		return "", err
	}

	signed, err := jwt.Sign(tok, jwt.WithKey(jwa.ES256, m.devPriv))
	if err != nil {
		return "", err
	}
	return string(signed), nil
}

// Handler returns a pure net/http middleware validating ES256 Bearer JWTs.
func (m *SupabaseAuthMiddleware) Handler() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
				httputil.WriteError(w, http.StatusUnauthorized, "authentication required")
				return
			}

			rawToken := strings.TrimPrefix(authHeader, "Bearer ")
			if rawToken == "" {
				httputil.WriteError(w, http.StatusUnauthorized, "invalid token format")
				return
			}

			var set jwk.Set
			if m.staticSet != nil {
				set = m.staticSet
			} else {
				var err error
				set, err = m.cache.Get(r.Context(), m.jwksURL)
				if err != nil {
					httputil.WriteError(w, http.StatusUnauthorized, "failed to retrieve public keys")
					return
				}
			}

			tok, err := jwt.Parse([]byte(rawToken),
				jwt.WithKeySet(set),
				jwt.WithValidate(true),
				jwt.WithAcceptableSkew(5*time.Second),
				jwt.WithAudience("authenticated"),
			)
			if err != nil {
				httputil.WriteError(w, http.StatusUnauthorized, "invalid or expired token")
				return
			}

			userID := tok.Subject()
			if userID == "" {
				httputil.WriteError(w, http.StatusUnauthorized, "missing subject claim")
				return
			}

			var email string
			if emailClaim, ok := tok.Get("email"); ok {
				if emailStr, ok := emailClaim.(string); ok {
					email = emailStr
				}
			}

			ctx := database.WithUserAuthContext(r.Context(), userID, email)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
