package handler

import (
	"net/http"
	"strconv"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/i18n"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/middleware"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/rag"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
	"github.com/go-chi/chi/v5"
)

// SchemeHandler exposes scheme catalog, supported languages, and RAG inspection endpoints.
type SchemeHandler struct {
	Store     store.Store
	Retriever *rag.Retriever
}

// ListLanguages handles GET /api/v1/languages.
func (h *SchemeHandler) ListLanguages(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"languages": i18n.SupportedLanguages(),
	})
}

// List handles GET /api/v1/schemes?state=&category=&q=.
func (h *SchemeHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	schemes, err := h.Store.ListSchemes(r.Context(), q.Get("state"), q.Get("category"), q.Get("q"))
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	if schemes == nil {
		schemes = []models.Scheme{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"schemes": schemes})
}

// GetBySlug handles GET /api/v1/schemes/{slug}.
func (h *SchemeHandler) GetBySlug(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	scheme, err := h.Store.GetSchemeBySlug(r.Context(), slug)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"scheme": scheme})
}

// SearchRAG handles GET /api/v1/rag/search?q=...&citizen_id=...&scheme=...&limit=5
// so developers and test tools can inspect vector retrieval scores directly.
func (h *SchemeHandler) SearchRAG(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")
	if query == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "Query parameter 'q' is required", "")
		return
	}

	limit := 5
	if rawLim := r.URL.Query().Get("limit"); rawLim != "" {
		if n, err := strconv.Atoi(rawLim); err == nil && n > 0 && n <= 20 {
			limit = n
		}
	}

	var citizen *models.Citizen
	if cid := r.URL.Query().Get("citizen_id"); cid != "" {
		claims, ok := middleware.ClaimsFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
			return
		}
		cs, err := h.Store.GetCitizen(r.Context(), claims, cid)
		if err != nil {
			handleStoreErr(w, err)
			return
		}
		citizen = &cs.Citizen
	}

	chunks, err := h.Retriever.RetrieveContext(r.Context(), citizen, query, r.URL.Query().Get("scheme"), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "RAG_SEARCH_FAILED", "Vector retrieval failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"query":  query,
		"chunks": chunks,
	})
}
