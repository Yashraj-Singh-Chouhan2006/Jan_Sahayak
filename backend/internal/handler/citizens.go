package handler

import (
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/middleware"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/storage"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
	"github.com/go-chi/chi/v5"
)

// CitizenHandler manages citizen profiles and vault summaries.
type CitizenHandler struct {
	Store   store.Store
	Storage storage.ObjectStorage
}

type createCitizenReq struct {
	FullName      string         `json:"full_name"`
	Phone         string         `json:"phone"`
	StateCode     string         `json:"state_code"`
	District      string         `json:"district"`
	PreferredLang string         `json:"preferred_lang"`
	ConsentGiven  bool           `json:"consent_given"`
	ProfileData   map[string]any `json:"profile_data"`
}

// Create handles POST /api/v1/citizens.
func (h *CitizenHandler) Create(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}

	var req createCitizenReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload", err.Error())
		return
	}
	if strings.TrimSpace(req.FullName) == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "full_name is required", "")
		return
	}

	stateCode := strings.ToUpper(strings.TrimSpace(req.StateCode))
	if stateCode == "" {
		stateCode = "ALL"
	}
	prefLang := strings.TrimSpace(req.PreferredLang)
	if prefLang == "" {
		prefLang = "hi-IN"
	}

	profileData := req.ProfileData
	if profileData == nil {
		profileData = map[string]any{}
	}
	profileData["full_name"] = strings.TrimSpace(req.FullName)
	profileData["state_code"] = stateCode
	if req.District != "" {
		profileData["district"] = strings.TrimSpace(req.District)
	}

	var consentAt *time.Time
	if req.ConsentGiven {
		now := time.Now().UTC()
		consentAt = &now
	}

	citizen := &models.Citizen{
		ManagedByUserID:   claims.UserID,
		FullName:          strings.TrimSpace(req.FullName),
		Phone:             strings.TrimSpace(req.Phone),
		StateCode:         stateCode,
		District:          strings.TrimSpace(req.District),
		PreferredLang:     prefLang,
		ProfileData:       profileData,
		ProfileProvenance: map[string]models.ProvenanceEntry{},
		ConsentGiven:      req.ConsentGiven,
		ConsentAt:         consentAt,
	}

	if err := h.Store.CreateCitizen(r.Context(), claims, citizen); err != nil {
		handleStoreErr(w, err)
		return
	}

	summary := models.CitizenSummary{
		Citizen:             *citizen,
		UploadedDocTypes:    []string{},
		ValidationWarnings:  []models.ValidationWarning{},
		HighestRiskSeverity: "LOW",
	}
	writeJSON(w, http.StatusCreated, map[string]any{"citizen": summary})
}

// List handles GET /api/v1/citizens.
func (h *CitizenHandler) List(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}
	list, err := h.Store.ListCitizens(r.Context(), claims)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	if list == nil {
		list = []models.CitizenSummary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"citizens": list})
}

// Get handles GET /api/v1/citizens/{citizenId}.
func (h *CitizenHandler) Get(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}
	citizenID := chi.URLParam(r, "citizenId")
	summary, err := h.Store.GetCitizen(r.Context(), claims, citizenID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"citizen": summary})
}

type updateCitizenReq struct {
	FullName      *string        `json:"full_name"`
	Phone         *string        `json:"phone"`
	StateCode     *string        `json:"state_code"`
	District      *string        `json:"district"`
	PreferredLang *string        `json:"preferred_lang"`
	ProfileData   map[string]any `json:"profile_data"`
}

// Update handles PATCH /api/v1/citizens/{citizenId}.
func (h *CitizenHandler) Update(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}
	citizenID := chi.URLParam(r, "citizenId")
	summary, err := h.Store.GetCitizen(r.Context(), claims, citizenID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	var req updateCitizenReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload", err.Error())
		return
	}

	c := summary.Citizen
	if req.FullName != nil && strings.TrimSpace(*req.FullName) != "" {
		c.FullName = strings.TrimSpace(*req.FullName)
		c.ProfileData["full_name"] = c.FullName
	}
	if req.Phone != nil {
		c.Phone = strings.TrimSpace(*req.Phone)
	}
	if req.StateCode != nil && strings.TrimSpace(*req.StateCode) != "" {
		c.StateCode = strings.ToUpper(strings.TrimSpace(*req.StateCode))
		c.ProfileData["state_code"] = c.StateCode
	}
	if req.District != nil {
		c.District = strings.TrimSpace(*req.District)
		c.ProfileData["district"] = c.District
	}
	if req.PreferredLang != nil && strings.TrimSpace(*req.PreferredLang) != "" {
		c.PreferredLang = strings.TrimSpace(*req.PreferredLang)
	}
	for k, v := range req.ProfileData {
		c.ProfileData[k] = v
		c.ProfileProvenance[k] = models.ProvenanceEntry{
			Source:     "manual_profile_edit",
			Confidence: 1.0,
			Verified:   true,
		}
	}

	if err := h.Store.UpdateCitizen(r.Context(), claims, &c); err != nil {
		handleStoreErr(w, err)
		return
	}
	updated, err := h.Store.GetCitizen(r.Context(), claims, c.ID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"citizen": updated})
}

// Delete handles DELETE /api/v1/citizens/{citizenId} for user-initiated data retention & erasure.
// It removes all stored encrypted documents first and then cascades citizen, conversation, and application records.
func (h *CitizenHandler) Delete(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}
	citizenID := chi.URLParam(r, "citizenId")
	if _, err := h.Store.GetCitizen(r.Context(), claims, citizenID); err != nil {
		handleStoreErr(w, err)
		return
	}

	deletedDocs := 0
	if docs, err := h.Store.ListDocumentsByCitizen(r.Context(), claims, citizenID); err == nil {
		for _, doc := range docs {
			if h.Storage != nil && strings.TrimSpace(doc.StoragePath) != "" {
				_ = h.Storage.Delete(r.Context(), doc.StoragePath)
			}
			deletedDocs++
		}
	}

	if err := h.Store.DeleteCitizen(r.Context(), claims, citizenID); err != nil {
		handleStoreErr(w, err)
		return
	}

	log.Printf("[PRIVACY] citizen_deleted id=%s docs_purged=%d actor_role=%s", citizenID, deletedDocs, claims.Role)
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted":      true,
		"citizen_id":   citizenID,
		"docs_purged":  deletedDocs,
	})
}
