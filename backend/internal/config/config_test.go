package config_test

import (
	"os"
	"strings"
	"testing"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/config"
)

func TestConfigSecurityDefaultsAndProductionValidation(t *testing.T) {
	t.Setenv("ENV", "development")
	t.Setenv("DEMO_MODE", "true")
	t.Setenv("AUTH_JWT_SECRET", "")
	t.Setenv("SUPABASE_JWT_SECRET", "")
	t.Setenv("SUPABASE_DATABASE_URL", "")

	cfg := config.Load()
	if cfg.AuthJWTSecret == "" || len(cfg.AuthJWTSecret) < 32 {
		t.Fatalf("expected generated CSPRNG secret in demo mode, got len=%d", len(cfg.AuthJWTSecret))
	}
	if strings.Contains(cfg.AuthJWTSecret, "jansahayak-local-otp-dev-jwt-secret-2026") {
		t.Fatalf("hardcoded static dev JWT secret must never be used")
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("development config should validate cleanly, got: %v", err)
	}

	prodBad := &config.Config{
		Env:                   "production",
		DemoMode:              false,
		AuthJWTSecret:         "change_me_for_production_otp_jwt_secret",
		DocumentEncryptionKey: "strong-32-byte-prod-key-abcdef1234",
	}
	if err := prodBad.Validate(); err == nil {
		t.Fatalf("expected placeholder AUTH_JWT_SECRET to fail production Validate()")
	}

	prodNoEnc := &config.Config{
		Env:           "production",
		DemoMode:      false,
		AuthJWTSecret: "strong-32-byte-prod-jwt-secret-key-9876",
	}
	if err := prodNoEnc.Validate(); err == nil {
		t.Fatalf("expected missing DOCUMENT_ENCRYPTION_KEY to fail production Validate()")
	}

	prodGood := &config.Config{
		Env:                   "production",
		DemoMode:              false,
		AuthJWTSecret:         "strong-32-byte-prod-jwt-secret-key-9876",
		DocumentEncryptionKey: "strong-32-byte-prod-key-abcdef1234",
	}
	if err := prodGood.Validate(); err != nil {
		t.Fatalf("valid production config failed: %v", err)
	}
	_ = os.Getenv("PORT")
}
