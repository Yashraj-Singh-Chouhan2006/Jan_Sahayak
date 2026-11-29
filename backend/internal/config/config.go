package config

import (
	"bufio"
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
	CORSAllowedOrigins    []string
	GeminiAPIKey          string
	GeminiGenerationModel string
	GeminiAudioModel      string
	GeminiEmbeddingModel  string
	GeminiEmbeddingDim    int
	SupabaseDatabaseURL   string
	SupabaseURL           string
	SupabaseAnonKey       string
	SupabaseServiceKey    string
	SupabaseJWTSecret     string
	SupabaseStorageBucket string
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

	return &Config{
		Port:                  getEnv("PORT", "8080"),
		Env:                   env,
		DemoMode:              demoMode,
		CORSAllowedOrigins:    splitCSV(getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:3000,http://127.0.0.1:3000")),
		GeminiAPIKey:          strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
		GeminiGenerationModel: getEnv("GEMINI_GENERATION_MODEL", "gemini-flash-latest"),
		GeminiAudioModel:      getEnv("GEMINI_AUDIO_MODEL", "gemini-flash-latest"),
		GeminiEmbeddingModel:  getEnv("GEMINI_EMBEDDING_MODEL", "gemini-embedding-2"),
		GeminiEmbeddingDim:    getEnvInt("GEMINI_EMBEDDING_DIM", 1536),
		SupabaseDatabaseURL:   strings.TrimSpace(dbURL),
		SupabaseURL:           strings.TrimRight(strings.TrimSpace(os.Getenv("SUPABASE_URL")), "/"),
		SupabaseAnonKey:       strings.TrimSpace(os.Getenv("SUPABASE_ANON_KEY")),
		SupabaseServiceKey:    strings.TrimSpace(os.Getenv("SUPABASE_SERVICE_ROLE_KEY")),
		SupabaseJWTSecret:     strings.TrimSpace(os.Getenv("SUPABASE_JWT_SECRET")),
		SupabaseStorageBucket: getEnv("SUPABASE_STORAGE_BUCKET", "citizen-docs"),
		SchemesDir:            getEnv("SCHEMES_DIR", resolveSchemesDir()),
	}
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
