package handler

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/middleware"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/ocr"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/storage"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const maxDocumentSizeBytes = 10 << 20 // 10 MB

// DocumentHandler manages Document Vault uploads, OCR extraction, and user verification.
type DocumentHandler struct {
	Store          store.Store
	AI             gemini.AIClient
	Storage        storage.ObjectStorage
	profileMergeMu sync.Mutex
}

// Upload handles POST /api/v1/citizens/{citizenId}/documents.
func (h *DocumentHandler) Upload(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}
	citizenID := chi.URLParam(r, "citizenId")

	r.Body = http.MaxBytesReader(w, r.Body, maxDocumentSizeBytes+4096)
	if err := r.ParseMultipartForm(maxDocumentSizeBytes); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_MULTIPART", "File too large or invalid multipart request (max 10MB)", err.Error())
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "FILE_REQUIRED", "Multipart field 'file' is required", err.Error())
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxDocumentSizeBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "READ_FAILED", "Could not read uploaded file", err.Error())
		return
	}
	if len(data) > maxDocumentSizeBytes {
		writeError(w, http.StatusBadRequest, "FILE_TOO_LARGE", "Document exceeds 10MB limit", "")
		return
	}

	mimeType := resolveMimeType(header.Header.Get("Content-Type"), header.Filename, data)
	docTypeHint := r.FormValue("doc_type_hint")
	autoVerify := strings.EqualFold(r.FormValue("auto_verify"), "true")

	doc, vaultWarnings, err := h.ProcessAndSaveDocument(r.Context(), claims, citizenID, header.Filename, mimeType, data, docTypeHint, autoVerify)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"document":       doc,
		"vault_warnings": vaultWarnings,
	})
}

// ProcessAndSaveDocument executes upload -> Gemini OCR -> Aadhaar masking -> persistence -> cross-doc checks.
// Shared cleanly by single-doc Upload and concurrent CSC BatchUpload.
func (h *DocumentHandler) ProcessAndSaveDocument(
	ctx context.Context,
	claims models.UserClaims,
	citizenID, filename, mimeType string,
	data []byte,
	docTypeHint string,
	autoVerify bool,
) (*models.CitizenDocument, []models.ValidationWarning, error) {
	if _, err := h.Store.GetCitizen(ctx, claims, citizenID); err != nil {
		return nil, nil, err
	}

	docID := uuid.NewString()
	ext := filepath.Ext(filename)
	if ext == "" {
		ext = ".bin"
	}
	objectPath := fmt.Sprintf("%s/%s/%s%s", claims.UserID, citizenID, docID, ext)

	if err := h.Storage.Upload(ctx, objectPath, mimeType, data); err != nil {
		return nil, nil, fmt.Errorf("upload object: %w", err)
	}

	ocrResult, err := h.AI.ExtractDocumentOCR(ctx, filename, mimeType, data, docTypeHint)
	if err != nil {
		return nil, nil, fmt.Errorf("ocr extraction: %w", err)
	}

	docType := normalizeDocType(ocrResult.DetectedDocType, docTypeHint)
	sanitizedFields := ocr.SanitizeExtractedFields(docType, ocrResult.ExtractedFields)

	doc := &models.CitizenDocument{
		ID:               docID,
		CitizenID:        citizenID,
		DocType:          docType,
		OriginalFilename: filename,
		MimeType:         mimeType,
		StoragePath:      objectPath,
		OCRStatus:        "completed",
		ImageQuality:     ocrResult.ImageQuality,
		ExtractedData:    sanitizedFields,
		FieldConfidences: ocrResult.FieldConfidences,
		IsVerifiedByUser: autoVerify,
		IssuedAt:         ocrResult.IssuedAt,
		ExpiresAt:        ocrResult.ExpiresAt,
	}

	doc.ValidationWarnings = ocr.EvaluateSingleDocument(doc, time.Now().UTC())
	if doc.ValidationWarnings == nil {
		doc.ValidationWarnings = []models.ValidationWarning{}
	}

	if err := h.Store.CreateDocument(ctx, doc); err != nil {
		return nil, nil, err
	}

	allDocs, err := h.Store.ListDocumentsByCitizen(ctx, claims, citizenID)
	if err != nil {
		return doc, doc.ValidationWarnings, nil
	}
	vaultWarnings := ocr.VerifyVaultConsistency(allDocs, time.Now().UTC())

	// Auto-merge high-confidence fields when autoVerify is true or citizen profile lacks them yet.
	// Serialized under profileMergeMu so concurrent batch workers do not lose updates.
	h.mergeAndSaveCitizenProfile(ctx, claims, citizenID, doc, autoVerify, !autoVerify)

	return doc, vaultWarnings, nil
}

// ListByCitizen handles GET /api/v1/citizens/{citizenId}/documents.
func (h *DocumentHandler) ListByCitizen(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}
	citizenID := chi.URLParam(r, "citizenId")
	docs, err := h.Store.ListDocumentsByCitizen(r.Context(), claims, citizenID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	if docs == nil {
		docs = []models.CitizenDocument{}
	}
	warnings := ocr.VerifyVaultConsistency(docs, time.Now().UTC())
	if warnings == nil {
		warnings = []models.ValidationWarning{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"documents":      docs,
		"vault_warnings": warnings,
	})
}

type verifyDocReq struct {
	IsVerifiedByUser bool           `json:"is_verified_by_user"`
	Overrides        map[string]any `json:"overrides"`
}

// Verify handles PATCH /api/v1/documents/{docId}/verify.
func (h *DocumentHandler) Verify(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}
	docID := chi.URLParam(r, "docId")
	doc, err := h.Store.GetDocument(r.Context(), claims, docID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	var req verifyDocReq
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload", err.Error())
		return
	}

	if doc.ExtractedData == nil {
		doc.ExtractedData = map[string]any{}
	}
	for k, v := range req.Overrides {
		doc.ExtractedData[k] = v
	}
	doc.ExtractedData = ocr.SanitizeExtractedFields(doc.DocType, doc.ExtractedData)
	doc.IsVerifiedByUser = req.IsVerifiedByUser
	doc.ValidationWarnings = ocr.EvaluateSingleDocument(doc, time.Now().UTC())

	if err := h.Store.UpdateDocument(r.Context(), doc); err != nil {
		handleStoreErr(w, err)
		return
	}

	// Merge verified fields into citizen profile for autonomous zero-reupload autofill.
	h.mergeAndSaveCitizenProfile(r.Context(), claims, doc.CitizenID, doc, true, false)

	docs, _ := h.Store.ListDocumentsByCitizen(r.Context(), claims, doc.CitizenID)
	vaultWarnings := ocr.VerifyVaultConsistency(docs, time.Now().UTC())
	if vaultWarnings == nil {
		vaultWarnings = []models.ValidationWarning{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"document":       doc,
		"vault_warnings": vaultWarnings,
	})
}

// Catalog handles GET /api/v1/document-types returning the full lineup of supported Vault documents.
func (h *DocumentHandler) Catalog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"document_types": ocr.DocumentCatalog(),
	})
}

// Lineup handles GET /api/v1/citizens/{citizenId}/lineup returning the citizen's slot-by-slot Vault checklist.
func (h *DocumentHandler) Lineup(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}
	citizenID := chi.URLParam(r, "citizenId")
	docs, err := h.Store.ListDocumentsByCitizen(r.Context(), claims, citizenID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"lineup":         ocr.BuildCitizenLineup(docs),
		"vault_warnings": ocr.VerifyVaultConsistency(docs, time.Now().UTC()),
	})
}

// Delete handles DELETE /api/v1/documents/{docId}.
func (h *DocumentHandler) Delete(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}
	docID := chi.URLParam(r, "docId")
	doc, err := h.Store.GetDocument(r.Context(), claims, docID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	_ = h.Storage.Delete(r.Context(), doc.StoragePath)
	if err := h.Store.DeleteDocument(r.Context(), claims, docID); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": docID})
}

func (h *DocumentHandler) mergeAndSaveCitizenProfile(
	ctx context.Context,
	claims models.UserClaims,
	citizenID string,
	doc *models.CitizenDocument,
	verified, onlyIfSparse bool,
) {
	h.profileMergeMu.Lock()
	defer h.profileMergeMu.Unlock()

	citizenSummary, err := h.Store.GetCitizen(ctx, claims, citizenID)
	if err != nil {
		return
	}
	if onlyIfSparse && len(citizenSummary.ProfileData) > 3 {
		return
	}
	mergeDocumentIntoCitizenProfile(&citizenSummary.Citizen, doc, verified)
	_ = h.Store.UpdateCitizen(ctx, claims, &citizenSummary.Citizen)
}

func mergeDocumentIntoCitizenProfile(citizen *models.Citizen, doc *models.CitizenDocument, verified bool) {
	if citizen.ProfileData == nil {
		citizen.ProfileData = map[string]any{}
	}
	if citizen.ProfileProvenance == nil {
		citizen.ProfileProvenance = map[string]models.ProvenanceEntry{}
	}

	for k, v := range doc.ExtractedData {
		if v == nil || strings.TrimSpace(fmt.Sprintf("%v", v)) == "" {
			continue
		}
		// Keep Aadhaar/primary identity name authoritative over passbook mismatch unless forced.
		if k == "full_name" && doc.DocType != "aadhaar" {
			if _, hasName := citizen.ProfileData["full_name"]; hasName {
				continue
			}
		}
		citizen.ProfileData[k] = v
		conf := doc.FieldConfidences[k]
		if conf == 0 {
			conf = 0.92
		}
		citizen.ProfileProvenance[k] = models.ProvenanceEntry{
			Source:      "vault:" + doc.DocType,
			SourceDocID: doc.ID,
			Confidence:  conf,
			Verified:    verified,
		}
	}
}

func normalizeDocType(detected, hint string) string {
	allowed := map[string]bool{
		"aadhaar": true, "pan": true, "bank_passbook": true,
		"income_certificate": true, "caste_certificate": true,
		"land_record": true, "ration_card": true, "samagra_id": true,
		"domicile_certificate": true, "photo": true, "other": true,
	}
	d := strings.ToLower(strings.TrimSpace(detected))
	if allowed[d] {
		return d
	}
	h := strings.ToLower(strings.TrimSpace(hint))
	if allowed[h] {
		return h
	}
	return "other"
}

func resolveMimeType(headerCT, filename string, data []byte) string {
	ct := strings.TrimSpace(strings.Split(headerCT, ";")[0])
	if ct != "" && ct != "application/octet-stream" {
		return ct
	}
	if ext := filepath.Ext(filename); ext != "" {
		if byExt := mime.TypeByExtension(ext); byExt != "" {
			return strings.Split(byExt, ";")[0]
		}
	}
	return http.DetectContentType(data)
}
