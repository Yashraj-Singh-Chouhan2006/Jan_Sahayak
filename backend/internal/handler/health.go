package handler

import (
	"net/http"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/storage"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
)

// HealthHandler serves health & runtime configuration diagnostics.
type HealthHandler struct {
	Store    store.Store
	AI       gemini.AIClient
	Storage  storage.ObjectStorage
	DemoMode bool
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
		"status":       "ok",
		"db":           dbStatus,
		"store_mode":   h.Store.Mode(),
		"ai_provider":  h.AI.ProviderName(),
		"storage_mode": h.Storage.Mode(),
		"demo_mode":    h.DemoMode,
	})
}
