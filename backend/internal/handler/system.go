package handler

import (
	"net/http"
	"strings"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
)

// SystemHandler reports AI provider status (generative Gemini/Ollama vs local fallback)
// and in local DEMO_MODE allows authenticated users to configure a Gemini API key at runtime.
type SystemHandler struct {
	Switchable *gemini.SwitchableClient
	AI         gemini.AIClient
	DemoMode   bool
	GenModel   string
	AudioModel string
	EmbedModel string
	EmbedDim   int
}

// GetAIStatus handles GET /api/v1/system/ai.
func (h *SystemHandler) GetAIStatus(w http.ResponseWriter, r *http.Request) {
	if h.Switchable != nil {
		status := h.Switchable.Status()
		status["can_configure_in_ui"] = h.DemoMode
		writeJSON(w, http.StatusOK, status)
		return
	}
	name := ""
	if h.AI != nil {
		name = h.AI.ProviderName()
	}
	isGen := strings.HasPrefix(name, "gemini-live") || strings.HasPrefix(name, "ollama-live")
	writeJSON(w, http.StatusOK, map[string]any{
		"is_generative":       isGen,
		"provider_name":       name,
		"provider_kind":       map[bool]string{true: "gemini", false: "local_fallback"}[isGen],
		"can_configure_in_ui": false,
	})
}

type setAIKeyReq struct {
	GeminiAPIKey string `json:"gemini_api_key"`
	Model        string `json:"model"`
}

// ConfigureAI handles POST /api/v1/system/ai (authenticated, local DEMO_MODE only).
func (h *SystemHandler) ConfigureAI(w http.ResponseWriter, r *http.Request) {
	if !h.DemoMode || h.Switchable == nil {
		writeError(w, http.StatusForbidden, "NOT_ALLOWED", "Runtime AI reconfiguration is only available in local DEMO_MODE; set GEMINI_API_KEY in backend env.", "")
		return
	}
	var req setAIKeyReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload", err.Error())
		return
	}

	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = h.GenModel
	}
	if model == "" {
		model = "gemini-2.5-flash"
	}

	if err := h.Switchable.ConfigureGemini(
		r.Context(),
		req.GeminiAPIKey,
		model,
		h.AudioModel,
		h.EmbedModel,
		h.EmbedDim,
	); err != nil {
		writeError(w, http.StatusBadRequest, "GEMINI_CONFIG_FAILED", err.Error(), "")
		return
	}

	status := h.Switchable.Status()
	status["can_configure_in_ui"] = h.DemoMode
	writeJSON(w, http.StatusOK, status)
}
