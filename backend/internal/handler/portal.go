package handler

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/middleware"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/portal"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
	"github.com/go-chi/chi/v5"
)

// PortalHandler serves portal registry discovery and user-controlled official portal session workflows.
type PortalHandler struct {
	Store    store.Store
	Registry *portal.Registry
}

// ListRegistry handles GET /api/v1/portal-registry.
func (h *PortalHandler) ListRegistry(w http.ResponseWriter, r *http.Request) {
	entries := h.Registry.List()
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

// GetRegistryEntry handles GET /api/v1/portal-registry/{slug}.
func (h *PortalHandler) GetRegistryEntry(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSpace(chi.URLParam(r, "slug"))
	if slug == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "scheme slug is required", "")
		return
	}
	scheme, err := h.Store.GetSchemeBySlug(r.Context(), slug)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		handleStoreErr(w, err)
		return
	}
	entry := h.Registry.Get(scheme, slug)
	writeJSON(w, http.StatusOK, map[string]any{"entry": entry})
}

// PrepareSession handles POST /api/v1/applications/{appId}/portal-session/prepare.
// Enforces explicit citizen consent and never stores portal credentials, cookies, or raw Aadhaar.
func (h *PortalHandler) PrepareSession(w http.ResponseWriter, r *http.Request) {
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

	var req portal.PreparePortalSessionRequest
	if r.ContentLength > 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload", err.Error())
			return
		}
	}
	if !req.PortalConsent {
		writeError(w, http.StatusUnprocessableEntity, "PORTAL_CONSENT_REQUIRED", portal.ErrPortalConsentReq.Error(), "")
		return
	}
	if len(app.MissingRequiredFields) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "MISSING_REQUIRED_FIELDS", "Complete missing required fields before opening official portal", strings.Join(app.MissingRequiredFields, ", "))
		return
	}
	if app.RiskLevel == "HIGH" {
		writeError(w, http.StatusUnprocessableEntity, "HIGH_REJECTION_RISK", "Resolve HIGH severity risks before portal session preparation", "")
		return
	}
	if app.RiskLevel == "MEDIUM" && !req.AcknowledgeMediumRisks {
		writeError(w, http.StatusUnprocessableEntity, "MEDIUM_RISK_CONFIRMATION_REQUIRED", "Acknowledge medium-severity warnings by setting acknowledge_medium_risks=true", "")
		return
	}

	if err := h.ensureReadyForPortalOpen(app); err != nil {
		writeError(w, http.StatusConflict, "INVALID_PORTAL_TRANSITION", err.Error(), app.PortalState)
		return
	}

	scheme, _ := h.Store.GetSchemeBySlug(r.Context(), app.SchemeSlug)
	entry := h.Registry.Get(scheme, app.SchemeSlug)
	adapter := portal.ResolveAdapter(entry)

	plan, err := adapter.PreparePortalSession(r.Context(), &citizenSummary.Citizen, app, entry, req)
	if err != nil {
		if errors.Is(err, portal.ErrOfficialAPINotAvail) {
			writeError(w, http.StatusNotImplemented, "OFFICIAL_API_UNAVAILABLE", err.Error(), entry.SchemeID)
			return
		}
		writeError(w, http.StatusUnprocessableEntity, "PORTAL_PREPARE_BLOCKED", err.Error(), "")
		return
	}

	app.PortalState = portal.StatePortalOpened
	app.PortalName = entry.OfficialPortalURL
	app.PortalLastError = ""
	plan.PortalState = app.PortalState

	if err := h.Store.UpdateApplication(r.Context(), claims, app); err != nil {
		handleStoreErr(w, err)
		return
	}

	log.Printf("[PORTAL] prepare app_id=%s scheme=%s method=%s state=%s", app.ID, app.SchemeSlug, entry.IntegrationMethod, app.PortalState)
	writeJSON(w, http.StatusOK, map[string]any{
		"application":    app,
		"session_plan":   plan,
		"registry_entry": entry,
	})
}

func (h *PortalHandler) ensureReadyForPortalOpen(app *models.Application) error {
	if app.PortalState == "" || app.PortalState == portal.StateDraft {
		if err := portal.CanTransition(app.PortalState, portal.StateReadyToApply); err != nil {
			return err
		}
		app.PortalState = portal.StateReadyToApply
	}
	return portal.CanTransition(app.PortalState, portal.StatePortalOpened)
}

type updatePortalStateReq struct {
	TargetState        string `json:"target_state"`
	ErrorMessage       string `json:"error_message,omitempty"`
	VerificationSource string `json:"verification_source,omitempty"`
}

// UpdateSessionState handles POST /api/v1/applications/{appId}/portal-session/state.
// Advances user-in-the-loop states (AWAITING_USER_ACTION, READY_FOR_FINAL_REVIEW, FAILED, or recovery)
// while blocking direct entry into SUBMITTED without verified acknowledgement evidence.
func (h *PortalHandler) UpdateSessionState(w http.ResponseWriter, r *http.Request) {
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

	var req updatePortalStateReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload", err.Error())
		return
	}

	target := strings.ToUpper(strings.TrimSpace(req.TargetState))
	if !portal.IsValidPortalState(target) {
		writeError(w, http.StatusBadRequest, "INVALID_PORTAL_STATE", "Unrecognized portal state", req.TargetState)
		return
	}
	if target == portal.StateSubmitted {
		writeError(w, http.StatusUnprocessableEntity, "OFFICIAL_EVIDENCE_REQUIRED", "Use /portal-session/confirm with final_review_approved and official acknowledgement evidence to mark SUBMITTED", "")
		return
	}
	if (target == portal.StatePendingVerification || target == portal.StateApproved || target == portal.StateRejected) &&
		strings.TrimSpace(req.VerificationSource) == "" {
		writeError(w, http.StatusUnprocessableEntity, "VERIFICATION_SOURCE_REQUIRED", "Post-submission status updates require an official verification_source", "")
		return
	}
	if err := portal.CanTransition(app.PortalState, target); err != nil {
		writeError(w, http.StatusConflict, "INVALID_PORTAL_TRANSITION", err.Error(), app.PortalState)
		return
	}

	app.PortalState = target
	if target == portal.StateFailed {
		app.PortalLastError = strings.TrimSpace(req.ErrorMessage)
	} else {
		app.PortalLastError = ""
	}
	if strings.TrimSpace(req.VerificationSource) != "" {
		app.StatusVerificationSource = strings.TrimSpace(req.VerificationSource)
	}

	if err := h.Store.UpdateApplication(r.Context(), claims, app); err != nil {
		handleStoreErr(w, err)
		return
	}

	log.Printf("[PORTAL] state app_id=%s new_state=%s", app.ID, app.PortalState)
	writeJSON(w, http.StatusOK, map[string]any{"application": app})
}

// ConfirmSubmission handles POST /api/v1/applications/{appId}/portal-session/confirm.
// Strictly requires final citizen approval and verifiable external government acknowledgement evidence.
func (h *PortalHandler) ConfirmSubmission(w http.ResponseWriter, r *http.Request) {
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

	var req portal.ConfirmSubmissionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload", err.Error())
		return
	}

	if err := portal.CanTransition(app.PortalState, portal.StateSubmitted); err != nil {
		writeError(w, http.StatusConflict, "INVALID_PORTAL_TRANSITION", "Application must reach READY_FOR_FINAL_REVIEW before recording official portal submission", app.PortalState)
		return
	}

	scheme, _ := h.Store.GetSchemeBySlug(r.Context(), app.SchemeSlug)
	entry := h.Registry.Get(scheme, app.SchemeSlug)
	adapter := portal.ResolveAdapter(entry)

	if err := adapter.VerifySubmissionEvidence(entry, req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "OFFICIAL_EVIDENCE_REQUIRED", err.Error(), "")
		return
	}

	now := time.Now().UTC()
	app.PortalState = portal.StateSubmitted
	app.ExternalRef = strings.TrimSpace(req.ExternalRef)
	app.PortalName = strings.TrimSpace(req.PortalName)
	if app.PortalName == "" {
		app.PortalName = entry.OfficialPortalURL
	}
	app.StatusVerificationSource = strings.TrimSpace(req.StatusVerificationSource)
	app.PortalSubmittedAt = &now
	app.PortalLastError = ""
	app.SubmissionEvidence = sanitizeSubmissionEvidence(req, now)
	app.Status = "submitted"
	app.SubmissionMode = entry.IntegrationMethod
	if app.SubmittedAt == nil {
		app.SubmittedAt = &now
	}

	if err := h.Store.UpdateApplication(r.Context(), claims, app); err != nil {
		handleStoreErr(w, err)
		return
	}

	log.Printf("[PORTAL] submitted app_id=%s scheme=%s source=%s", app.ID, app.SchemeSlug, app.StatusVerificationSource)
	writeJSON(w, http.StatusOK, map[string]any{"application": app})
}

func sanitizeSubmissionEvidence(req portal.ConfirmSubmissionRequest, recordedAt time.Time) map[string]any {
	ev := map[string]any{
		"acknowledgement_text": strings.TrimSpace(req.AcknowledgementText),
		"portal_url":           strings.TrimSpace(req.PortalURL),
		"final_review_approved": req.FinalReviewApproved,
		"recorded_at":           recordedAt.Format(time.RFC3339),
	}
	for k, v := range req.ExtraEvidence {
		lower := strings.ToLower(k)
		if strings.Contains(lower, "cookie") ||
			strings.Contains(lower, "password") ||
			strings.Contains(lower, "token") ||
			strings.Contains(lower, "aadhaar") ||
			strings.Contains(lower, "otp") ||
			strings.Contains(lower, "secret") {
			continue
		}
		ev[k] = v
	}
	return ev
}
