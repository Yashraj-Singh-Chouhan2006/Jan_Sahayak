package config

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config holds all runtime settings for the JanSahayak Go backend.
type Config struct {
	Port                  string
	Env                   string
	DemoMode              bool
	FrontendURL           string
	CORSAllowedOrigins    []string
	AuthJWTSecret         string
	CSCOperatorPhones     []string
	FirebaseProjectID     string
	FirebaseWebAPIKey     string
	FirebaseAuthDomain    string
	FirebaseAppID         string
	GeminiAPIKey          string
	GeminiGenerationModel string
	GeminiAudioModel      string
	GeminiEmbeddingModel  string
	GeminiEmbeddingDim    int
	GroqAPIKey            string
	GroqModel             string
	OllamaBaseURL         string
	OllamaModel           string
	SupabaseDatabaseURL   string
	SupabaseURL           string
	SupabaseAnonKey       string
	SupabaseServiceKey    string
	SupabaseJWTSecret     string
	SupabaseStorageBucket string
	DocumentEncryptionKey string
	SchemesDir            string
}

// Load reads .env files if present (without overriding existing OS env vars)
// and returns a populated Config with safe defaults for local development.
func Load() *Config {
	loadDotEnv(".env")
	loadDotEnv(filepath.Join("..", ".env"))

	env := getEnv("ENV", "development")
	dbURL := os.Getenv("SUPABASE_DATABASE_URL")
	demoMode := getEnvBool("DEMO_MODE", dbURL == "" && env != "production")
	supabaseJWTSecret := strings.TrimSpace(os.Getenv("SUPABASE_JWT_SECRET"))

	authJWTSecret := strings.TrimSpace(os.Getenv("AUTH_JWT_SECRET"))
	if authJWTSecret == "" {
		authJWTSecret = supabaseJWTSecret
	}
	if IsWeakSecret(authJWTSecret) {
		authJWTSecret = ""
	}
	if authJWTSecret == "" && demoMode && strings.ToLower(env) != "production" {
		authJWTSecret = generateRandomHexSecret(32)
	}

	geminiKey := strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	if geminiKey == "" {
		geminiKey = strings.TrimSpace(os.Getenv("GOOGLE_API_KEY"))
	}

	return &Config{
		Port:                  getEnv("PORT", "8080"),
		Env:                   env,
		DemoMode:              demoMode,
		FrontendURL:           strings.TrimRight(getEnv("FRONTEND_URL", "http://localhost:3000"), "/"),
		CORSAllowedOrigins:    splitCSV(getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:3000,http://127.0.0.1:3000")),
		AuthJWTSecret:         authJWTSecret,
		CSCOperatorPhones:     splitCSV(os.Getenv("CSC_OPERATOR_PHONES")),
		FirebaseProjectID:     getEnv("FIREBASE_PROJECT_ID", strings.TrimSpace(os.Getenv("NEXT_PUBLIC_FIREBASE_PROJECT_ID"))),
		FirebaseWebAPIKey:     getEnv("FIREBASE_WEB_API_KEY", strings.TrimSpace(os.Getenv("NEXT_PUBLIC_FIREBASE_API_KEY"))),
		FirebaseAuthDomain:    getEnv("FIREBASE_AUTH_DOMAIN", strings.TrimSpace(os.Getenv("NEXT_PUBLIC_FIREBASE_AUTH_DOMAIN"))),
		FirebaseAppID:         getEnv("FIREBASE_APP_ID", strings.TrimSpace(os.Getenv("NEXT_PUBLIC_FIREBASE_APP_ID"))),
		GeminiAPIKey:          geminiKey,
		GeminiGenerationModel: getEnv("GEMINI_GENERATION_MODEL", "gemini-2.5-flash"),
		GeminiAudioModel:      getEnv("GEMINI_AUDIO_MODEL", "gemini-2.5-flash"),
		GeminiEmbeddingModel:  getEnv("GEMINI_EMBEDDING_MODEL", "gemini-embedding-001"),
		GeminiEmbeddingDim:    getEnvInt("GEMINI_EMBEDDING_DIM", 1536),
		GroqAPIKey:            strings.TrimSpace(os.Getenv("GROQ_API_KEY")),
		GroqModel:             getEnv("GROQ_MODEL", "openai/gpt-oss-120b"),
		OllamaBaseURL:         strings.TrimRight(strings.TrimSpace(os.Getenv("OLLAMA_BASE_URL")), "/"),
		OllamaModel:           getEnv("OLLAMA_MODEL", "qwen2.5:3b"),
		SupabaseDatabaseURL:   strings.TrimSpace(dbURL),
		SupabaseURL:           strings.TrimRight(strings.TrimSpace(os.Getenv("SUPABASE_URL")), "/"),
		SupabaseAnonKey:       strings.TrimSpace(os.Getenv("SUPABASE_ANON_KEY")),
		SupabaseServiceKey:    strings.TrimSpace(os.Getenv("SUPABASE_SERVICE_ROLE_KEY")),
		SupabaseJWTSecret:     supabaseJWTSecret,
		SupabaseStorageBucket: getEnv("SUPABASE_STORAGE_BUCKET", "citizen-docs"),
		DocumentEncryptionKey: strings.TrimSpace(os.Getenv("DOCUMENT_ENCRYPTION_KEY")),
		SchemesDir:            getEnv("SCHEMES_DIR", resolveSchemesDir()),
	}
}

// Validate enforces strict non-placeholder security secrets before production startup.
func (c *Config) Validate() error {
	if !strings.EqualFold(c.Env, "production") {
		return nil
	}
	if c.DemoMode {
		return fmt.Errorf("DEMO_MODE cannot be enabled when ENV=production")
	}
	if IsWeakSecret(c.AuthJWTSecret) && IsWeakSecret(c.SupabaseJWTSecret) {
		return fmt.Errorf("strong AUTH_JWT_SECRET or SUPABASE_JWT_SECRET (>=16 chars, non-placeholder) is required in production")
	}
	if IsWeakSecret(c.DocumentEncryptionKey) {
		return fmt.Errorf("DOCUMENT_ENCRYPTION_KEY (>=16 chars) is required in production to encrypt raw uploaded documents at rest")
	}
	return nil
}

// IsWeakSecret detects empty, short, or sample placeholder secrets.
func IsWeakSecret(s string) bool {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) < 16 {
		return true
	}
	low := strings.ToLower(trimmed)
	for _, bad := range []string{
		"change_me",
		"your_supabase",
		"your_gemini",
		"jansahayak-local-otp-dev-jwt-secret-2026",
	} {
		if strings.Contains(low, bad) {
			return true
		}
	}
	return false
}

func generateRandomHexSecret(numBytes int) string {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	return hex.EncodeToString(buf)
}

func resolveSchemesDir() string {
	candidates := []string{
		filepath.Join("data", "schemes"),
		filepath.Join("backend", "data", "schemes"),
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && info.IsDir() {
			return c
		}
	}
	return filepath.Join("data", "schemes")
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		val := strings.Trim(strings.TrimSpace(v), `"'`)
		if key != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
}

func getEnv(key, fallback string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(val)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func getEnvBool(key string, fallback bool) bool {
	val := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if val == "" {
		return fallback
	}
	return val == "true" || val == "1" || val == "yes"
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
