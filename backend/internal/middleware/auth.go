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

// AuthConfig controls JWT verification (OTP/Supabase) vs local dummy-data demo mode.
type AuthConfig struct {
	JWTSecret    string
	OTPJWTSecret string
	DemoMode     bool
}

// RequireAuth validates Bearer JWTs (Supabase JWT when JWTSecret is set, or OTP session JWT
// via OTPJWTSecret). Only when DemoMode is true AND JWTSecret is empty AND no Authorization
// header is provided does it honor explicit X-Demo-Role headers for local dev/testing.
func RequireAuth(cfg AuthConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := strings.TrimSpace(r.Header.Get("Authorization"))

			if authHeader != "" {
				secret := cfg.JWTSecret
				if secret == "" {
					secret = cfg.OTPJWTSecret
				}
				if secret == "" {
					writeAuthError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Token verification secret not configured")
					return
				}
				claims, err := parseJWT(authHeader, secret)
				if err != nil {
					writeAuthError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid or expired bearer token")
					return
				}
				ctx := context.WithValue(r.Context(), claimsContextKey{}, claims)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			if cfg.JWTSecret != "" {
				writeAuthError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing bearer authorization token")
				return
			}

			if !cfg.DemoMode {
				writeAuthError(w, http.StatusUnauthorized, "AUTH_NOT_CONFIGURED", "Authorization token is required outside DEMO_MODE")
				return
			}

			role := strings.TrimSpace(strings.ToLower(r.Header.Get("X-Demo-Role")))
			if role == "" {
				writeAuthError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Login with OTP (Bearer token) or set X-Demo-Role in local demo mode")
				return
			}

			var demoClaims models.UserClaims
			switch role {
			case "citizen":
				demoClaims = models.UserClaims{
					UserID: DemoCitizenUserID,
					Role:   "citizen",
					Email:  "ramesh.demo@jansahayak.local",
					Phone:  "+919826012345",
				}
			case "csc_operator":
				demoClaims = models.UserClaims{
					UserID: DemoOperatorUserID,
					Role:   "csc_operator",
					Email:  "vikram.csc@jansahayak.local",
					Phone:  "+919999999999",
				}
			default:
				writeAuthError(w, http.StatusForbidden, "INVALID_DEMO_ROLE", "X-Demo-Role must be 'citizen' or 'csc_operator'")
				return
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

func parseJWT(authHeader, secret string) (models.UserClaims, error) {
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
	phone, _ := mapClaims["phone"].(string)

	// SECURITY: Trust ONLY server-controlled app_metadata.role (never client-editable user_metadata).
	role := "citizen"
	if appMeta, ok := mapClaims["app_metadata"].(map[string]any); ok {
		if r, ok := appMeta["role"].(string); ok {
			switch strings.ToLower(strings.TrimSpace(r)) {
			case "admin", "csc_operator", "citizen":
				role = strings.ToLower(strings.TrimSpace(r))
			}
		}
	}

	return models.UserClaims{
		UserID: sub,
		Role:   role,
		Email:  email,
		Phone:  phone,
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
