package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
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
	AI       gemini.AIClient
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
	scheme, _ := h.Store.GetSchemeBySlug(r.Context(), app.SchemeSlug)
	entry := h.Registry.Get(scheme, app.SchemeSlug)

	if entry.PortalFamily != portal.PortalFamilyJanSamarth && len(app.MissingRequiredFields) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "MISSING_REQUIRED_FIELDS", "Complete missing required fields before opening official portal", strings.Join(app.MissingRequiredFields, ", "))
		return
	}
	if app.RiskLevel == "HIGH" && entry.PortalFamily != portal.PortalFamilyJanSamarth {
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
	populateSchemePlanMetadata(plan, scheme, &citizenSummary.Citizen, app)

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

// LaunchBrowserSession handles POST /api/v1/applications/{appId}/portal-session/launch.
// Opens a visible ephemeral Chrome/Edge window via Playwright Companion to the real official portal
// and auto-fills all safe non-sensitive fields while stopping at OTP/CAPTCHA/Submit human gates.
func (h *PortalHandler) LaunchBrowserSession(w http.ResponseWriter, r *http.Request) {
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
	if app.RiskLevel == "MEDIUM" && !req.AcknowledgeMediumRisks {
		writeError(w, http.StatusUnprocessableEntity, "MEDIUM_RISK_CONFIRMATION_REQUIRED", "Acknowledge medium-severity warnings by setting acknowledge_medium_risks=true", "")
		return
	}

	scheme, _ := h.Store.GetSchemeBySlug(r.Context(), app.SchemeSlug)
	entry := h.Registry.Get(scheme, app.SchemeSlug)
	adapter := portal.ResolveAdapter(entry)

	plan, err := adapter.PreparePortalSession(r.Context(), &citizenSummary.Citizen, app, entry, req)
	if err == nil {
		populateSchemePlanMetadata(plan, scheme, &citizenSummary.Citizen, app)
	} else {
		appURL := entry.ApplicationURL
		if appURL == "" {
			appURL = entry.OfficialPortalURL
		}
		if appURL == "" {
			appURL = "https://www.myscheme.gov.in"
		}
		safeProfile := portal.BuildSafeCitizenProfile(&citizenSummary.Citizen, app)
		var fields []portal.MappedPortalField
		for k, v := range safeProfile {
			fields = append(fields, portal.MappedPortalField{
				InternalField:    k,
				Value:            v,
				PortalLabelHints: []string{strings.ReplaceAll(k, "_", " "), k},
				InputType:        "text",
				PortalStep:       "Application Form",
				Source:           "citizen_profile." + k,
				SourceType:       "user_profile",
				Verified:         true,
				Confidence:       0.94,
			})
		}
		schemeName := app.SchemeSlug
		if scheme != nil && scheme.NameEn != "" {
			schemeName = scheme.NameEn
		}
		plan = &portal.PortalSessionPlan{
			ApplicationID:     app.ID,
			SchemeSlug:        app.SchemeSlug,
			SchemeNameEn:      schemeName,
			IntegrationMethod: entry.IntegrationMethod,
			OfficialPortalURL: entry.OfficialPortalURL,
			ApplicationURL:    appURL,
			PortalState:       portal.StatePortalOpened,
			PopulatedFields:   fields,
			CitizenProfile:    safeProfile,
		}
		populateSchemePlanMetadata(plan, scheme, &citizenSummary.Citizen, app)
	}

	planBytes, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "PLAN_ENCODE_FAILED", "Failed to encode portal plan", err.Error())
		return
	}

	absPlan := filepath.Join(os.TempDir(), "jansahayak-plan-"+appID+".json")
	if err := os.WriteFile(absPlan, planBytes, 0o600); err != nil {
		writeError(w, http.StatusInternalServerError, "TEMP_FILE_FAILED", "Failed to write temp plan", err.Error())
		return
	}

	runnerPath := filepath.Join("..", "playwright-companion", "src", "pmkisanRunner.mjs")
	if _, statErr := os.Stat(runnerPath); statErr != nil {
		runnerPath = filepath.Join("playwright-companion", "src", "pmkisanRunner.mjs")
	}
	absRunner, _ := filepath.Abs(runnerPath)
	liveFramePath := filepath.Join(os.TempDir(), "jansahayak-frame-"+appID+".jpg")
	controlPath := filepath.Join(os.TempDir(), "jansahayak-ctrl-"+appID+".jsonl")
	statusPath := filepath.Join(os.TempDir(), "jansahayak-status-"+appID+".json")
	_ = os.Remove(liveFramePath)
	_ = os.Remove(controlPath)
	_ = os.Remove(statusPath)

	cmd := exec.Command("node", absRunner, absPlan, liveFramePath, controlPath, statusPath)
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	env := append(os.Environ(), "JANSAHAYAK_API_BASE=http://127.0.0.1:"+port)
	if strings.TrimSpace(os.Getenv("JANSAHAYAK_HEADLESS")) == "" {
		env = append(env, "JANSAHAYAK_HEADLESS=0")
	}
	cmd.Env = env
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	log.Printf("[PORTAL] stage=LAUNCH_SPAWN app_id=%s scheme=%s runner=%s url=%s headless=%s", app.ID, app.SchemeSlug, absRunner, plan.ApplicationURL, os.Getenv("JANSAHAYAK_HEADLESS"))
	if startErr := cmd.Start(); startErr != nil {
		log.Printf("[PORTAL] stage=LAUNCH_SPAWN_FAILED app_id=%s err=%v", app.ID, startErr)
		writeError(w, http.StatusInternalServerError, "LAUNCH_FAILED", "Could not launch Playwright browser companion", startErr.Error())
		return
	}
	go func() {
		_ = cmd.Wait()
		_ = os.Remove(absPlan)
	}()

	log.Printf("[PORTAL] launched live Playwright browser for app=%s url=%s family=%s", app.ID, plan.ApplicationURL, entry.PortalFamily)
	writeJSON(w, http.StatusOK, map[string]any{
		"launched":     true,
		"portal_url":   plan.ApplicationURL,
		"frame_url":    "/api/v1/applications/" + appID + "/portal-session/frame",
		"status_url":   "/api/v1/applications/" + appID + "/portal-session/status",
		"session_plan": plan,
	})
}

// GetSessionStatus handles GET /api/v1/applications/{appId}/portal-session/status.
// Returns real-time Universal Agent execution state, discovered/mapped/filled fields, barriers & accuracy telemetry.
func (h *PortalHandler) GetSessionStatus(w http.ResponseWriter, r *http.Request) {
	appID := chi.URLParam(r, "appId")
	if strings.ContainsAny(appID, "/\\") || strings.Contains(appID, "..") || appID == "" {
		writeError(w, http.StatusBadRequest, "INVALID_APP_ID", "Invalid application ID", "")
		return
	}
	statusPath := filepath.Join(os.TempDir(), "jansahayak-status-"+appID+".json")
	data, err := os.ReadFile(statusPath)
	if err != nil || len(data) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{
			"state":   "DISCOVERING",
			"pending": true,
		})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// GetLiveFrame handles GET /api/v1/applications/{appId}/portal-session/frame.
// Streams the latest JPEG screenshot of the live Playwright browser session for in-app viewing.
func (h *PortalHandler) GetLiveFrame(w http.ResponseWriter, r *http.Request) {
	appID := chi.URLParam(r, "appId")
	if strings.ContainsAny(appID, "/\\") || strings.Contains(appID, "..") || appID == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	framePath := filepath.Join(os.TempDir(), "jansahayak-frame-"+appID+".jpg")
	data, err := os.ReadFile(framePath)
	if err != nil || len(data) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

type portalControlReq struct {
	Type   string  `json:"type"`
	DeltaY float64 `json:"delta_y,omitempty"`
	X      float64 `json:"x,omitempty"`
	Y      float64 `json:"y,omitempty"`
	Text   string  `json:"text,omitempty"`
	Key    string  `json:"key,omitempty"`
}

// ControlLiveSession handles POST /api/v1/applications/{appId}/portal-session/control.
// Forwards user scroll/click events into the active in-app Playwright browser session.
func (h *PortalHandler) ControlLiveSession(w http.ResponseWriter, r *http.Request) {
	appID := chi.URLParam(r, "appId")
	if strings.ContainsAny(appID, "/\\") || strings.Contains(appID, "..") || appID == "" {
		writeError(w, http.StatusBadRequest, "INVALID_APP_ID", "Invalid application ID", "")
		return
	}
	var req portalControlReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid control payload", err.Error())
		return
	}
	line, err := json.Marshal(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "ENCODE_FAILED", "Could not encode control event", err.Error())
		return
	}
	ctrlPath := filepath.Join(os.TempDir(), "jansahayak-ctrl-"+appID+".jsonl")
	f, err := os.OpenFile(ctrlPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "CONTROL_FAILED", "Could not write control event", err.Error())
		return
	}
	_, _ = f.Write(append(line, '\n'))
	_ = f.Close()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type nextActionElement struct {
	Index int    `json:"index"`
	Tag   string `json:"tag"`
	Text  string `json:"text"`
	Href  string `json:"href"`
}

type nextActionReq struct {
	SchemeName      string              `json:"scheme_name"`
	CurrentURL      string              `json:"current_url"`
	PageTitle       string              `json:"page_title"`
	FormInputsCount int                 `json:"form_inputs_count"`
	InputHints      []string            `json:"input_hints,omitempty"`
	Elements        []nextActionElement `json:"elements"`
}

// NextPortalAction handles POST /api/v1/portal/next-action.
// Uses Groq LLM (or heuristic fallback) to understand a live government portal page
// and decide which Apply / Registration button to click next or whether to fill the form.
func (h *PortalHandler) NextPortalAction(w http.ResponseWriter, r *http.Request) {
	var req nextActionReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload", err.Error())
		return
	}
	hasRealForm := false
	if req.FormInputsCount >= 4 {
		for _, hint := range req.InputHints {
			low := strings.ToLower(hint)
			if strings.Contains(low, "name") || strings.Contains(low, "aadhaar") || strings.Contains(low, "mobile") ||
				strings.Contains(low, "bank") || strings.Contains(low, "ifsc") || strings.Contains(low, "district") ||
				strings.Contains(low, "state") || strings.Contains(low, "dob") {
				hasRealForm = true
				break
			}
		}
	}
	if hasRealForm {
		writeJSON(w, http.StatusOK, map[string]any{
			"action":        "fill_form",
			"element_index": -1,
			"reason":        "Application form inputs detected on page",
		})
		return
	}

	if sw, ok := h.AI.(*gemini.SwitchableClient); ok && sw.IsGenerative() {
		clickables := make([]gemini.PortalMonitorClickable, 0, len(req.Elements))
		for _, el := range req.Elements {
			clickables = append(clickables, gemini.PortalMonitorClickable{
				Index: el.Index,
				Tag:   el.Tag,
				Text:  el.Text,
				Href:  el.Href,
			})
		}
		if dec, err := sw.MonitorPortalStep(r.Context(), gemini.PortalMonitorInput{
			SchemeName: req.SchemeName,
			CurrentURL: req.CurrentURL,
			PageTitle:  req.PageTitle,
			Clickables: clickables,
		}); err == nil && dec != nil {
			if dec.Mode == "NAVIGATE" && dec.ClickIndex >= 0 {
				writeJSON(w, http.StatusOK, map[string]any{
					"action":        "click",
					"element_index": dec.ClickIndex,
					"reason":        dec.Reason,
				})
				return
			}
			if dec.Mode == "SCROLL_DOWN" {
				writeJSON(w, http.StatusOK, map[string]any{
					"action":        "scroll_down",
					"element_index": -1,
					"reason":        dec.Reason,
				})
				return
			}
		}
	}

	if groqKey := strings.TrimSpace(os.Getenv("GROQ_API_KEY")); groqKey != "" && len(req.Elements) > 0 {
		model := strings.TrimSpace(os.Getenv("GROQ_MODEL"))
		if model == "" {
			model = "openai/gpt-oss-120b"
		}
		elems := req.Elements
		if len(elems) > 40 {
			elems = elems[:40]
		}
		ctxBytes, _ := json.Marshal(map[string]any{
			"scheme_name": req.SchemeName,
			"current_url": req.CurrentURL,
			"page_title":  req.PageTitle,
			"elements":    elems,
		})
		bodyBytes, _ := json.Marshal(map[string]any{
			"model":       model,
			"temperature": 0.1,
			"response_format": map[string]string{
				"type": "json_object",
			},
			"messages": []map[string]string{
				{
					"role": "system",
					"content": `You are a web navigation planner for Indian government welfare portals.
Given visible links/buttons on the current page, pick the ONE best element index to reach the scheme's online application / registration / beneficiary login form.
Prefer buttons/links like "Apply Now", "Apply Online", "Enroll", "Register", "New Farmer Registration", "New Registration", "Farmer Corner", "Citizen Login", "Online Application", "Proceed to Apply".
Avoid "Home", "Contact Us", "FAQ", "Privacy Policy", "Twitter", "Facebook".
If no relevant button is visible, return action="scroll_down" or action="done".
Return ONLY JSON: {"action":"click|scroll_down|done","element_index":number,"reason":"short explanation"}`,
				},
				{"role": "user", "content": string(ctxBytes)},
			},
		})
		httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, "https://api.groq.com/openai/v1/chat/completions", bytes.NewReader(bodyBytes))
		if err == nil {
			httpReq.Header.Set("Content-Type", "application/json")
			httpReq.Header.Set("Authorization", "Bearer "+groqKey)
			client := &http.Client{Timeout: 8 * time.Second}
			if resp, err := client.Do(httpReq); err == nil {
				raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
				resp.Body.Close()
				if resp.StatusCode < 300 {
					var gResp struct {
						Choices []struct {
							Message struct {
								Content string `json:"content"`
							} `json:"message"`
						} `json:"choices"`
					}
					if json.Unmarshal(raw, &gResp) == nil && len(gResp.Choices) > 0 {
						var decision map[string]any
						if json.Unmarshal([]byte(gResp.Choices[0].Message.Content), &decision) == nil {
							writeJSON(w, http.StatusOK, decision)
							return
						}
					}
				}
			}
		}
	}

	bestIdx := -1
	bestScore := 0
	for _, el := range req.Elements {
		low := strings.ToLower(el.Text + " " + el.Href)
		score := 0
		for _, kw := range []string{"apply now", "apply online", "enroll", "enrol", "new farmer registration", "new registration", "register", "farmer corner", "online application", "proceed to apply", "beneficiary", "apply", "registration", "आवेदन", "पंजीकरण", "नामांकन"} {
			if strings.Contains(low, kw) {
				score += 10
			}
		}
		if strings.Contains(low, "faq") || strings.Contains(low, "contact") || strings.Contains(low, "twitter") {
			score -= 10
		}
		if score > bestScore {
			bestScore = score
			bestIdx = el.Index
		}
	}
	if bestIdx >= 0 {
		writeJSON(w, http.StatusOK, map[string]any{
			"action":        "click",
			"element_index": bestIdx,
			"reason":        "Matched application/registration control",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"action":        "scroll_down",
		"element_index": -1,
		"reason":        "Scrolling down to inspect more portal controls",
	})
}

type brainInputControl struct {
	Index        int      `json:"index"`
	Tag          string   `json:"tag"`
	Type         string   `json:"type"`
	Label        string   `json:"label"`
	CurrentValue string   `json:"current_value"`
	Options      []string `json:"options,omitempty"`
}

type brainStepReq struct {
	SchemeName string              `json:"scheme_name"`
	CurrentURL string              `json:"current_url"`
	PageTitle  string              `json:"page_title"`
	StepNumber int                 `json:"step_number"`
	FormData   map[string]any      `json:"form_data"`
	Clickables []nextActionElement `json:"clickables"`
	Inputs     []brainInputControl `json:"inputs"`
}

// AgentBrainStep handles POST /api/v1/portal/agent-step.
// Observe -> Think (Groq LLM) -> Act: inspects visible DOM controls & citizen form_data,
// and returns intelligent field-fill mappings, button clicks, scrolls, or human-gate pauses.
func (h *PortalHandler) AgentBrainStep(w http.ResponseWriter, r *http.Request) {
	var req brainStepReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload", err.Error())
		return
	}

	if sw, ok := h.AI.(*gemini.SwitchableClient); ok && sw.IsGenerative() {
		ctrls := make([]gemini.PortalMonitorControl, 0, len(req.Inputs))
		for _, inp := range req.Inputs {
			ctrls = append(ctrls, gemini.PortalMonitorControl{
				Index:        inp.Index,
				Tag:          inp.Tag,
				Type:         inp.Type,
				Label:        inp.Label,
				CurrentValue: inp.CurrentValue,
				Options:      inp.Options,
			})
		}
		clicks := make([]gemini.PortalMonitorClickable, 0, len(req.Clickables))
		for _, cl := range req.Clickables {
			clicks = append(clicks, gemini.PortalMonitorClickable{
				Index: cl.Index,
				Tag:   cl.Tag,
				Text:  cl.Text,
				Href:  cl.Href,
			})
		}
		if dec, err := sw.MonitorPortalStep(r.Context(), gemini.PortalMonitorInput{
			SchemeName:     req.SchemeName,
			CurrentURL:     req.CurrentURL,
			PageTitle:      req.PageTitle,
			StepNumber:     req.StepNumber,
			CitizenProfile: req.FormData,
			Controls:       ctrls,
			Clickables:     clicks,
		}); err == nil && dec != nil {
			switch dec.Mode {
			case "FILL":
				fields := make([]map[string]any, 0, len(dec.Fills))
				for _, f := range dec.Fills {
					fields = append(fields, map[string]any{"index": f.ControlIndex, "value": f.Value})
				}
				writeJSON(w, http.StatusOK, map[string]any{"action": "fill_fields", "fields": fields, "reason": dec.Reason})
				return
			case "NAVIGATE", "NEXT_STEP":
				idx := dec.ClickIndex
				if dec.NextStepIndex >= 0 {
					idx = dec.NextStepIndex
				}
				if idx >= 0 {
					writeJSON(w, http.StatusOK, map[string]any{"action": "click", "element_index": idx, "reason": dec.Reason})
					return
				}
			case "PAUSE_FOR_HUMAN":
				writeJSON(w, http.StatusOK, map[string]any{"action": "pause_for_human", "reason": dec.UserMessage})
				return
			}
		}
	}

	if groqKey := strings.TrimSpace(os.Getenv("GROQ_API_KEY")); groqKey != "" {
		model := "openai/gpt-oss-20b"
		clickables := req.Clickables
		if len(clickables) > 30 {
			clickables = clickables[:30]
		}
		inputs := req.Inputs
		if len(inputs) > 25 {
			inputs = inputs[:25]
		}
		ctxBytes, _ := json.Marshal(map[string]any{
			"scheme_name": req.SchemeName,
			"current_url": req.CurrentURL,
			"page_title":  req.PageTitle,
			"step":        req.StepNumber,
			"citizen_data": req.FormData,
			"inputs":      inputs,
			"clickables":  clickables,
		})
		bodyBytes, _ := json.Marshal(map[string]any{
			"model":       model,
			"temperature": 0.1,
			"response_format": map[string]string{
				"type": "json_object",
			},
			"messages": []map[string]string{
				{
					"role": "system",
					"content": `You are JanSahayak's autonomous web browser brain for Indian government portals.
Analyze the current page's visible inputs and clickable buttons/links along with citizen_data.
Rules:
1. NEVER fill or bypass Aadhaar, OTP, CAPTCHA, password, or final Submit buttons — if only OTP/CAPTCHA/Submit remains, return {"action":"pause_for_human","reason":"..."}.
2. If unfilled safe form inputs match citizen_data (name, father/spouse, dob, gender, mobile, state, district, bank_name, bank_ifsc, bank_account_no, annual_income, caste_category, address, land_area), return:
   {"action":"fill_fields","fields":[{"index":number,"value":"string"}],"reason":"..."}
   For <select> inputs, pick the closest matching string from that input's options list.
3. Otherwise, if a button/link leads toward Apply / Enroll / Register / Farmer Corner / Next / Proceed, return:
   {"action":"click","element_index":number,"reason":"..."}
4. If nothing relevant is visible yet, return {"action":"scroll_down","reason":"..."}.
Return ONLY valid JSON.`,
				},
				{"role": "user", "content": string(ctxBytes)},
			},
		})
		httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, "https://api.groq.com/openai/v1/chat/completions", bytes.NewReader(bodyBytes))
		if err == nil {
			httpReq.Header.Set("Content-Type", "application/json")
			httpReq.Header.Set("Authorization", "Bearer "+groqKey)
			client := &http.Client{Timeout: 10 * time.Second}
			if resp, err := client.Do(httpReq); err == nil {
				raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
				resp.Body.Close()
				if resp.StatusCode < 300 {
					var gResp struct {
						Choices []struct {
							Message struct {
								Content string `json:"content"`
							} `json:"message"`
						} `json:"choices"`
					}
					if json.Unmarshal(raw, &gResp) == nil && len(gResp.Choices) > 0 {
						var decision map[string]any
						if json.Unmarshal([]byte(gResp.Choices[0].Message.Content), &decision) == nil {
							writeJSON(w, http.StatusOK, decision)
							return
						}
					}
				}
			}
		}
	}

	// Deterministic fallback if Groq is unavailable/rate-limited
	var fills []map[string]any
	for _, inp := range req.Inputs {
		if strings.TrimSpace(inp.CurrentValue) != "" {
			continue
		}
		low := strings.ToLower(inp.Label)
		if strings.Contains(low, "aadhaar") || strings.Contains(low, "otp") || strings.Contains(low, "captcha") {
			continue
		}
		for k, v := range req.FormData {
			if strings.Contains(low, strings.ReplaceAll(k, "_", " ")) || (k == "applicant_name" && strings.Contains(low, "name")) {
				fills = append(fills, map[string]any{"index": inp.Index, "value": v})
				break
			}
		}
	}
	if len(fills) > 0 {
		writeJSON(w, http.StatusOK, map[string]any{
			"action": "fill_fields",
			"fields": fills,
			"reason": "Auto-filling matched form inputs",
		})
		return
	}
	for _, cl := range req.Clickables {
		low := strings.ToLower(cl.Text + " " + cl.Href)
		if strings.Contains(low, "apply") || strings.Contains(low, "enroll") || strings.Contains(low, "enrol") ||
			strings.Contains(low, "register") || strings.Contains(low, "farmer corner") || strings.Contains(low, "guest farmer") ||
			strings.Contains(low, "crop insurance") || strings.Contains(low, "beneficiary") || strings.Contains(low, "online") {
			writeJSON(w, http.StatusOK, map[string]any{
				"action":        "click",
				"element_index": cl.Index,
				"reason":        "Clicking " + cl.Text,
			})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"action": "scroll_down",
		"reason": "Scrolling down to inspect page",
	})
}

// AIMonitorStep handles POST /api/v1/portal/ai-monitor.
// Supervises Playwright navigation, homepage search, unseen form semantic mapping,
// and human-gate pauses using live Gemini Vision + DOM telemetry (or smart heuristic fallback).
func (h *PortalHandler) AIMonitorStep(w http.ResponseWriter, r *http.Request) {
	var req gemini.PortalMonitorInput
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload", err.Error())
		return
	}
	var pm gemini.PortalMonitorClient
	if h.AI != nil {
		if candidate, ok := h.AI.(gemini.PortalMonitorClient); ok {
			pm = candidate
		}
	}
	if pm == nil {
		pm = gemini.NewDemoFallbackClient(1536)
	}
	dec, err := pm.MonitorPortalStep(r.Context(), req)
	if err != nil {
		log.Printf("[PORTAL-AI] monitor step error (%v); degrading to local heuristic", err)
		dec, _ = gemini.NewDemoFallbackClient(1536).MonitorPortalStep(r.Context(), req)
	}
	writeJSON(w, http.StatusOK, dec)
}

func populateSchemePlanMetadata(plan *portal.PortalSessionPlan, scheme *models.Scheme, citizen *models.Citizen, app *models.Application) {
	if plan == nil {
		return
	}
	if len(plan.CitizenProfile) == 0 && (citizen != nil || app != nil) {
		plan.CitizenProfile = portal.BuildSafeCitizenProfile(citizen, app)
	}
	if scheme != nil {
		if plan.SchemeNameEn == "" && scheme.NameEn != "" {
			plan.SchemeNameEn = scheme.NameEn
		}
		if plan.MySchemeURL == "" {
			if raw, ok := scheme.EligibilityRules["myscheme_url"].(string); ok && strings.TrimSpace(raw) != "" {
				plan.MySchemeURL = strings.TrimSpace(raw)
			} else if scheme.Slug != "" {
				plan.MySchemeURL = "https://www.myscheme.gov.in/schemes/" + scheme.Slug
			}
		}
	} else if plan.MySchemeURL == "" && plan.SchemeSlug != "" {
		plan.MySchemeURL = "https://www.myscheme.gov.in/schemes/" + plan.SchemeSlug
	}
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
