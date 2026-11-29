package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/golang-jwt/jwt/v5"
)

type claimsContextKey struct{}

const (
	// DemoOperatorUserID matches the seeded CSC operator in dummy/demo mode.
	DemoOperatorUserID = "00000000-0000-0000-0000-000000000001"
	// DemoCitizenUserID matches the seeded citizen user (Ramesh Patel) in dummy/demo mode.
	DemoCitizenUserID = "00000000-0000-0000-0000-000000000002"
)

// AuthConfig controls JWT verification vs local dummy-data demo mode.
type AuthConfig struct {
	JWTSecret string
	DemoMode  bool
}

// RequireAuth validates Supabase Bearer JWTs when JWTSecret is set.
// Only when DemoMode is true AND JWTSecret is empty (local dummy-data development)
// does it bind seeded demo claims based on the X-Demo-Role header.
func RequireAuth(cfg AuthConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := strings.TrimSpace(r.Header.Get("Authorization"))

			if cfg.JWTSecret != "" {
				claims, err := parseSupabaseJWT(authHeader, cfg.JWTSecret)
				if err != nil {
					writeAuthError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid or missing bearer token")
					return
				}
				ctx := context.WithValue(r.Context(), claimsContextKey{}, claims)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			if !cfg.DemoMode {
				writeAuthError(w, http.StatusUnauthorized, "AUTH_NOT_CONFIGURED", "SUPABASE_JWT_SECRET is required outside DEMO_MODE")
				return
			}

			role := strings.TrimSpace(strings.ToLower(r.Header.Get("X-Demo-Role")))
			var demoClaims models.UserClaims
			if role == "citizen" {
				demoClaims = models.UserClaims{
					UserID: DemoCitizenUserID,
					Role:   "citizen",
					Email:  "ramesh.demo@jansahayak.local",
				}
			} else {
				demoClaims = models.UserClaims{
					UserID: DemoOperatorUserID,
					Role:   "csc_operator",
					Email:  "vikram.csc@jansahayak.local",
				}
			}

			ctx := context.WithValue(r.Context(), claimsContextKey{}, demoClaims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// ClaimsFromContext retrieves authenticated user claims injected by RequireAuth.
func ClaimsFromContext(ctx context.Context) (models.UserClaims, bool) {
	claims, ok := ctx.Value(claimsContextKey{}).(models.UserClaims)
	return claims, ok
}

func parseSupabaseJWT(authHeader, secret string) (models.UserClaims, error) {
	if !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		return models.UserClaims{}, errors.New("missing bearer prefix")
	}
	tokenStr := strings.TrimSpace(authHeader[7:])
	if tokenStr == "" {
		return models.UserClaims{}, errors.New("empty token")
	}

	parsed, err := jwt.Parse(tokenStr, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(secret), nil
	})
	if err != nil || !parsed.Valid {
		return models.UserClaims{}, errors.New("invalid token")
	}

	mapClaims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return models.UserClaims{}, errors.New("invalid claims")
	}

	sub, _ := mapClaims["sub"].(string)
	if sub == "" {
		return models.UserClaims{}, errors.New("missing sub claim")
	}
	email, _ := mapClaims["email"].(string)

	role := "citizen"
	if appMeta, ok := mapClaims["app_metadata"].(map[string]any); ok {
		if r, ok := appMeta["role"].(string); ok && r != "" {
			role = r
		}
	}
	if userMeta, ok := mapClaims["user_metadata"].(map[string]any); ok && role == "citizen" {
		if r, ok := userMeta["role"].(string); ok && r != "" {
			role = r
		}
	}

	return models.UserClaims{
		UserID: sub,
		Role:   role,
		Email:  email,
	}, nil
}

func writeAuthError(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{
			"code":    code,
			"message": msg,
		},
	})
}
