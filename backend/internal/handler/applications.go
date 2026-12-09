package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/agent"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/middleware"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/pdf"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/portal"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
	"github.com/go-chi/chi/v5"
)

// ApplicationHandler manages auto-filled drafts, manual review edits, PDF generation, and submissions.
type ApplicationHandler struct {
	Store    store.Store
	Registry *portal.Registry
}

type autofillReq struct {
	CitizenID      string         `json:"citizen_id"`
	SchemeSlug     string         `json:"scheme_slug"`
	ConversationID string         `json:"conversation_id,omitempty"`
	ExtraAnswers   map[string]any `json:"extra_answers,omitempty"`
}

// Autofill handles POST /api/v1/applications/autofill.
func (h *ApplicationHandler) Autofill(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}

	var req autofillReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload", err.Error())
		return
	}
	if strings.TrimSpace(req.CitizenID) == "" || strings.TrimSpace(req.SchemeSlug) == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "citizen_id and scheme_slug are required", "")
		return
	}

	citizenSummary, err := h.Store.GetCitizen(r.Context(), claims, req.CitizenID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	docs, err := h.Store.ListDocumentsByCitizen(r.Context(), claims, req.CitizenID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	scheme, err := h.Store.GetSchemeBySlug(r.Context(), req.SchemeSlug)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	var conv *models.Conversation
	if req.ConversationID != "" {
		conv, err = h.Store.GetConversation(r.Context(), claims, req.ConversationID)
		if err != nil {
			handleStoreErr(w, err)
			return
		}
		if conv.CitizenID != req.CitizenID {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "Conversation does not belong to citizen", "")
			return
		}
	}

	draft := agent.BuildApplicationDraft(&citizenSummary.Citizen, docs, scheme, conv, req.ExtraAnswers, claims.UserID, nil)
	if err := h.Store.CreateApplication(r.Context(), claims, draft); err != nil {
		handleStoreErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"application": draft})
}

// List handles GET /api/v1/applications?citizen_id=&status=.
func (h *ApplicationHandler) List(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}
	q := r.URL.Query()
	apps, err := h.Store.ListApplications(r.Context(), claims, q.Get("citizen_id"), q.Get("status"))
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	if apps == nil {
		apps = []models.Application{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"applications": apps})
}

// Get handles GET /api/v1/applications/{appId}.
func (h *ApplicationHandler) Get(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}
	appID := chi.URLParam(r, "appId")
	app, err := h.Store.GetApplication(r.Context(), claims, appID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"application": app})
}

type updateAppReq struct {
	FormData map[string]any `json:"form_data"`
}

// Update handles PATCH /api/v1/applications/{appId}.
func (h *ApplicationHandler) Update(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}
	appID := chi.URLParam(r, "appId")
	app, err := h.Store.GetApplication(r.Context(), claims, appID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	if app.Status == "submitted" {
		writeError(w, http.StatusConflict, "ALREADY_SUBMITTED", "Submitted applications cannot be modified", "")
		return
	}

	var req updateAppReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload", err.Error())
		return
	}

	if app.FormData == nil {
		app.FormData = map[string]any{}
	}
	if app.FieldProvenance == nil {
		app.FieldProvenance = map[string]models.ProvenanceEntry{}
	}
	for k, v := range req.FormData {
		app.FormData[k] = v
		app.FieldProvenance[k] = models.ProvenanceEntry{
			Source:     "manual_preview_edit",
			Confidence: 1.0,
			Verified:   true,
		}
	}

	citizenSummary, err := h.Store.GetCitizen(r.Context(), claims, app.CitizenID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	docs, err := h.Store.ListDocumentsByCitizen(r.Context(), claims, app.CitizenID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	scheme, err := h.Store.GetSchemeBySlug(r.Context(), app.SchemeSlug)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	agent.RecomputeApplicationRisks(&citizenSummary.Citizen, docs, scheme, app)
	if err := h.Store.UpdateApplication(r.Context(), claims, app); err != nil {
		handleStoreErr(w, err)
		return
	}

	// If a live Playwright browser session is active for this application, hot-reload its plan JSON
	// and enqueue a `refill` control event so newly supplied details auto-populate immediately.
	absPlan := filepath.Join(os.TempDir(), "jansahayak-plan-"+app.ID+".json")
	if _, statErr := os.Stat(absPlan); statErr == nil && h.Registry != nil {
		entry := h.Registry.Get(scheme, app.SchemeSlug)
		adapter := portal.ResolveAdapter(entry)
		if updatedPlan, planErr := adapter.PreparePortalSession(r.Context(), &citizenSummary.Citizen, app, entry, portal.PreparePortalSessionRequest{
			PortalConsent:          true,
			AcknowledgeMediumRisks: true,
		}); planErr == nil && updatedPlan != nil {
			if scheme != nil && updatedPlan.SchemeNameEn == "" {
				updatedPlan.SchemeNameEn = scheme.NameEn
			}
			if rawPlan, mErr := json.MarshalIndent(updatedPlan, "", "  "); mErr == nil {
				_ = os.WriteFile(absPlan, rawPlan, 0o600)
			}
		}
		ctrlPath := filepath.Join(os.TempDir(), "jansahayak-ctrl-"+app.ID+".jsonl")
		if f, oErr := os.OpenFile(ctrlPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); oErr == nil {
			_, _ = f.Write([]byte("{\"type\":\"refill\"}\n"))
			_ = f.Close()
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"application": app})
}

type submitReq struct {
	AcknowledgeMediumRisk bool `json:"acknowledge_medium_risk"`
}

// Submit handles POST /api/v1/applications/{appId}/submit.
func (h *ApplicationHandler) Submit(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}
	appID := chi.URLParam(r, "appId")
	app, err := h.Store.GetApplication(r.Context(), claims, appID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	if app.Status == "submitted" {
		writeJSON(w, http.StatusOK, map[string]any{"application": app})
		return
	}

	var req submitReq
	if r.ContentLength > 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload", err.Error())
			return
		}
	}

	if len(app.MissingRequiredFields) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "MISSING_REQUIRED_FIELDS", "Complete missing required fields before submitting", strings.Join(app.MissingRequiredFields, ", "))
		return
	}
	if app.RiskLevel == "HIGH" {
		writeError(w, http.StatusUnprocessableEntity, "HIGH_REJECTION_RISK", "Resolve HIGH severity risks (expired/missing documents or eligibility cap) before submission", "")
		return
	}
	if app.RiskLevel == "MEDIUM" && !req.AcknowledgeMediumRisk {
		writeError(w, http.StatusUnprocessableEntity, "MEDIUM_RISK_CONFIRMATION_REQUIRED", "Confirm medium-severity warnings (e.g. minor name mismatch) by setting acknowledge_medium_risk=true", "")
		return
	}

	now := time.Now().UTC()
	app.Status = "submitted"
	app.SubmissionMode = "local_packet_prepared"
	app.Disclaimer = "Locally prepared application packet ONLY — NOT submitted to any official government portal. File on the scheme's official portal using this verified PDF packet or Browser-Assisted Workflow."
	app.SubmittedAt = &now
	app.TrackingRef = agent.GenerateTrackingRef(app.SchemeSlug, app.ID)
	if app.PortalState == "" || app.PortalState == "DRAFT" {
		app.PortalState = "READY_TO_APPLY"
	}

	if err := h.Store.UpdateApplication(r.Context(), claims, app); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"application": app})
}

// DownloadPDF handles GET /api/v1/applications/{appId}/pdf.
func (h *ApplicationHandler) DownloadPDF(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}
	appID := chi.URLParam(r, "appId")
	app, err := h.Store.GetApplication(r.Context(), claims, appID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	citizenSummary, err := h.Store.GetCitizen(r.Context(), claims, app.CitizenID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	scheme, err := h.Store.GetSchemeBySlug(r.Context(), app.SchemeSlug)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	pdfBytes, err := pdf.RenderApplicationSummary(&citizenSummary.Citizen, scheme, app)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "PDF_RENDER_FAILED", "Could not generate PDF summary", err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="jansahayak-%s.pdf"`, app.SchemeSlug))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdfBytes)
}
