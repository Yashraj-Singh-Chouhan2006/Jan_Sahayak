package handler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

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

var errUnsupportedFileType = errors.New("unsupported or mismatched file signature")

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
		if errors.Is(err, errUnsupportedFileType) {
			writeError(w, http.StatusBadRequest, "UNSUPPORTED_FILE_TYPE", "Uploaded file failed signature validation (allowed: JPEG, PNG, WebP, GIF, BMP, TIFF, PDF, plain UTF-8 text)", err.Error())
			return
		}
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
	if strings.ContainsAny(citizenID, "/\\") || strings.Contains(citizenID, "..") {
		return nil, nil, store.ErrNotFound
	}
	if _, err := h.Store.GetCitizen(ctx, claims, citizenID); err != nil {
		return nil, nil, err
	}

	safeFilename := filepath.Base(strings.ReplaceAll(strings.TrimSpace(filename), "\\", "/"))
	if safeFilename == "." || safeFilename == "/" || safeFilename == "" {
		safeFilename = "document"
	}
	canonicalMime, err := validateUploadedDocument(safeFilename, mimeType, data)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", errUnsupportedFileType, err)
	}
	mimeType = canonicalMime
	filename = safeFilename

	docID := uuid.NewString()
	ext := strings.ToLower(filepath.Ext(safeFilename))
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

	if err := h.Store.CreateDocument(ctx, claims, doc); err != nil {
		return nil, nil, err
	}

	allDocs, err := h.Store.ListDocumentsByCitizen(ctx, claims, citizenID)
	if err != nil {
		log.Printf("WARN document vault consistency list failed (citizen=%s): %v", citizenID, err)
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

	if err := h.Store.UpdateDocument(r.Context(), claims, doc); err != nil {
		handleStoreErr(w, err)
		return
	}

	// Merge verified fields into citizen profile for autonomous zero-reupload autofill.
	h.mergeAndSaveCitizenProfile(r.Context(), claims, doc.CitizenID, doc, true, false)

	docs, listErr := h.Store.ListDocumentsByCitizen(r.Context(), claims, doc.CitizenID)
	if listErr != nil {
		log.Printf("WARN verify list documents failed (citizen=%s): %v", doc.CitizenID, listErr)
	}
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
	if len(doc.ExtractedData) == 0 {
		return
	}
	if !verified && doc.ImageQuality != "good" {
		return
	}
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
	if err := h.Store.UpdateCitizen(ctx, claims, &citizenSummary.Citizen); err != nil {
		log.Printf("WARN merge document profile update failed (citizen=%s doc=%s): %v", citizenID, doc.ID, err)
	}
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
		conf := doc.FieldConfidences[k]
		if !verified && conf > 0 && conf < 0.75 {
			continue
		}
		// Keep Aadhaar/primary identity name authoritative over passbook mismatch unless forced.
		if k == "full_name" && doc.DocType != "aadhaar" {
			if _, hasName := citizen.ProfileData["full_name"]; hasName {
				continue
			}
		}
		citizen.ProfileData[k] = v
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
	aliases := map[string]string{
		"caste":       "caste_certificate",
		"income":      "income_certificate",
		"ration":      "ration_card",
		"samagra":     "samagra_id",
		"passbook":    "bank_passbook",
		"land":        "land_record",
		"domicile":    "domicile_certificate",
		"marksheet10": "marksheet_10",
		"marksheet12": "marksheet_12",
		"birth":       "birth_certificate",
	}
	allowed := map[string]bool{
		"aadhaar": true, "pan": true, "bank_passbook": true,
		"income_certificate": true, "caste_certificate": true,
		"land_record": true, "ration_card": true, "samagra_id": true,
		"domicile_certificate": true, "marksheet_10": true, "marksheet_12": true,
		"birth_certificate": true, "photo": true, "other": true,
	}
	norm := func(val string) string {
		v := strings.ToLower(strings.TrimSpace(val))
		if mapped, ok := aliases[v]; ok {
			v = mapped
		}
		if allowed[v] {
			return v
		}
		return ""
	}
	if v := norm(detected); v != "" && v != "other" {
		return v
	}
	if v := norm(hint); v != "" {
		return v
	}
	return "other"
}

// validateUploadedDocument verifies magic-byte file signatures against allowed document types
// and rejects HTML/SVG/script/executable payloads or spoofed extensions.
func validateUploadedDocument(filename, declaredMime string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("empty file")
	}
	sample := data
	if len(sample) > 512 {
		sample = sample[:512]
	}
	lowHead := strings.ToLower(strings.TrimSpace(string(sample)))
	for _, badSig := range []string{"<html", "<!doctype html", "<script", "<svg", "<?php", "#!/"} {
		if strings.Contains(lowHead, badSig) {
			return "", fmt.Errorf("markup or script content is not allowed (%s)", badSig)
		}
	}
	if bytes.HasPrefix(data, []byte("MZ")) || bytes.HasPrefix(data, []byte("\x7fELF")) {
		return "", fmt.Errorf("executable binaries are not allowed")
	}

	detected := strings.Split(http.DetectContentType(data), ";")[0]
	if bytes.HasPrefix(data, []byte("%PDF-")) {
		detected = "application/pdf"
	} else if (len(data) >= 4 && ((data[0] == 'I' && data[1] == 'I' && data[2] == 42 && data[3] == 0) || (data[0] == 'M' && data[1] == 'M' && data[2] == 0 && data[3] == 42))) {
		detected = "image/tiff"
	}

	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	switch ext {
	case ".jpg", ".jpeg":
		if detected != "image/jpeg" {
			return "", fmt.Errorf("file extension %s does not match signature %s", ext, detected)
		}
	case ".png":
		if detected != "image/png" {
			return "", fmt.Errorf("file extension .png does not match signature %s", detected)
		}
	case ".webp":
		if detected != "image/webp" {
			return "", fmt.Errorf("file extension .webp does not match signature %s", detected)
		}
	case ".gif":
		if detected != "image/gif" {
			return "", fmt.Errorf("file extension .gif does not match signature %s", detected)
		}
	case ".bmp":
		if detected != "image/bmp" {
			return "", fmt.Errorf("file extension .bmp does not match signature %s", detected)
		}
	case ".tif", ".tiff":
		if detected != "image/tiff" {
			return "", fmt.Errorf("file extension %s does not match signature %s", ext, detected)
		}
	case ".pdf":
		if detected != "application/pdf" {
			return "", fmt.Errorf("file extension .pdf does not match signature %s", detected)
		}
	case ".txt":
		if detected != "text/plain" || !utf8.Valid(data) {
			return "", fmt.Errorf("text file must be valid non-HTML UTF-8 text (got %s)", detected)
		}
	}

	allowed := map[string]bool{
		"image/jpeg":      true,
		"image/png":       true,
		"image/webp":      true,
		"image/gif":       true,
		"image/bmp":       true,
		"image/tiff":      true,
		"application/pdf": true,
	}
	if detected == "text/plain" && (ext == ".txt" || strings.HasPrefix(strings.ToLower(declaredMime), "text/plain")) && utf8.Valid(data) {
		return "text/plain", nil
	}
	if !allowed[detected] {
		return "", fmt.Errorf("disallowed detected content type %q", detected)
	}
	return detected, nil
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
