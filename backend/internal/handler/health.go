package handler

import (
	"fmt"
	"html"
	"net/http"
	"strings"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/storage"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
)

// HealthHandler serves health, root API landing page, & runtime configuration diagnostics.
type HealthHandler struct {
	Store       store.Store
	AI          gemini.AIClient
	Switchable  *gemini.SwitchableClient
	Storage     storage.ObjectStorage
	DemoMode    bool
	FrontendURL string
}

// Root handles GET / so visiting http://localhost:8080 in a browser displays a useful API status page
// instead of "404 page not found", while JSON callers receive machine-readable endpoint metadata.
func (h *HealthHandler) Root(w http.ResponseWriter, r *http.Request) {
	frontendURL := h.FrontendURL
	if frontendURL == "" {
		frontendURL = "http://localhost:3000"
	}

	if strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/html") {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width,initial-scale=1" />
  <title>JanSahayak Go Backend API</title>
  <style>
    body { font-family: system-ui, -apple-system, sans-serif; background:#FDF8EE; color:#4A2C12; margin:0; padding:32px 16px; }
    .card { max-width:640px; margin:0 auto; background:#FFFDF8; border:1.5px solid #EDE0CA; border-radius:20px; padding:24px; box-shadow:0 10px 28px rgba(74,44,18,0.08); }
    h1 { margin:0 0 8px; font-size:1.6rem; }
    .pill { display:inline-block; background:#D7E7C8; color:#2C6B43; font-weight:700; font-size:0.82rem; padding:4px 10px; border-radius:999px; margin-bottom:14px; }
    .btn { display:inline-block; background:#EC764E; color:#fff; text-decoration:none; font-weight:700; padding:10px 18px; border-radius:999px; margin:8px 0 18px; }
    ul { padding-left:20px; line-height:1.8; }
    a { color:#2C6B43; font-weight:600; }
    code { background:#F3EAD9; padding:2px 6px; border-radius:6px; }
  </style>
</head>
<body>
  <div class="card">
    <span class="pill">RUNNING • %s</span>
    <h1>JanSahayak Backend API Server</h1>
    <p>This port (<code>:8080</code>) serves the Go REST API, Hybrid RAG engine, Document OCR Vault, and OTP Auth service. Open the Citizen/CSC web interface on port <code>:3000</code>:</p>
    <a class="btn" href="%s">Open JanSahayak Frontend UI (%s) →</a>
    <ul>
      <li>AI Provider: <code>%s</code></li>
      <li>Store Mode: <code>%s</code></li>
      <li>Storage: <code>%s</code></li>
    </ul>
    <h3>Public API Endpoints</h3>
    <ul>
      <li><a href="/healthz">GET /healthz</a> — Health &amp; diagnostics JSON</li>
      <li><a href="/api/v1/auth/config">GET /api/v1/auth/config</a> — OTP &amp; Firebase auth config</li>
      <li><a href="/api/v1/system/ai">GET /api/v1/system/ai</a> — Live generative AI status</li>
      <li><a href="/api/v1/schemes">GET /api/v1/schemes</a> — 2,070+ indexed schemes catalog</li>
      <li><a href="/api/v1/languages">GET /api/v1/languages</a> — 11 supported Indian languages</li>
      <li><a href="/api/v1/document-types">GET /api/v1/document-types</a> — Document Vault catalog</li>
    </ul>
  </div>
</body>
</html>`,
			html.EscapeString(h.Store.Mode()),
			html.EscapeString(frontendURL),
			html.EscapeString(frontendURL),
			html.EscapeString(h.AI.ProviderName()),
			html.EscapeString(h.Store.Mode()),
			html.EscapeString(h.Storage.Mode()),
		)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"service":       "jansahayak-api",
		"status":        "ok",
		"frontend_url":  frontendURL,
		"store_mode":    h.Store.Mode(),
		"ai_provider":   h.AI.ProviderName(),
		"is_generative": h.isGenerative(),
		"storage_mode":  h.Storage.Mode(),
		"demo_mode":     h.DemoMode,
		"endpoints": []string{
			"/healthz",
			"/api/v1/system/ai",
			"/api/v1/auth/config",
			"/api/v1/auth/otp/send",
			"/api/v1/auth/otp/verify",
			"/api/v1/auth/firebase",
			"/api/v1/auth/me",
			"/api/v1/schemes",
			"/api/v1/languages",
			"/api/v1/document-types",
		},
	})
}

func (h *HealthHandler) isGenerative() bool {
	if h.Switchable != nil {
		return h.Switchable.IsGenerative()
	}
	if h.AI == nil {
		return false
	}
	name := h.AI.ProviderName()
	return strings.HasPrefix(name, "gemini-live") || strings.HasPrefix(name, "ollama-live")
}

// Get handles GET /healthz.
func (h *HealthHandler) Get(w http.ResponseWriter, r *http.Request) {
	dbStatus := "connected"
	if err := h.Store.Ping(r.Context()); err != nil {
		dbStatus = "error: " + err.Error()
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status": "degraded",
			"db":     dbStatus,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"db":            dbStatus,
		"store_mode":    h.Store.Mode(),
		"ai_provider":   h.AI.ProviderName(),
		"is_generative": h.isGenerative(),
		"storage_mode":  h.Storage.Mode(),
		"demo_mode":     h.DemoMode,
	})
}
