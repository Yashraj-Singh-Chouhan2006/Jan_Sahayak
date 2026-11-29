package handler

import (
	"io"
	"net/http"
	"strings"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/middleware"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
	"golang.org/x/sync/errgroup"
)

// CSCHandler powers the Jan Seva Kendra batch operator dashboard and concurrent OCR upload.
type CSCHandler struct {
	Store      store.Store
	DocHandler *DocumentHandler
}

// Dashboard handles GET /api/v1/csc/dashboard.
func (h *CSCHandler) Dashboard(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}
	if claims.Role != "csc_operator" && claims.Role != "admin" {
		writeError(w, http.StatusForbidden, "CSC_ROLE_REQUIRED", "CSC / Jan Seva Kendra operator role required", "")
		return
	}

	citizens, err := h.Store.ListCitizens(r.Context(), claims)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	schemes, _ := h.Store.ListSchemes(r.Context(), "", "", "")
	apps, _ := h.Store.ListApplications(r.Context(), claims, "", "")

	appsByCitizen := make(map[string][]models.Application)
	readyTotal, submittedTotal := 0, 0
	for _, a := range apps {
		appsByCitizen[a.CitizenID] = append(appsByCitizen[a.CitizenID], a)
		if a.Status == "ready" {
			readyTotal++
		} else if a.Status == "submitted" {
			submittedTotal++
		}
	}

	queue := make([]models.CSCCitizenQueueItem, 0, len(citizens))
	totalDocs, riskAlerts := 0, 0

	for _, cs := range citizens {
		totalDocs += cs.DocumentCount
		if cs.HighestRiskSeverity == "HIGH" || cs.HighestRiskSeverity == "MEDIUM" {
			riskAlerts++
		}

		uploadedSet := make(map[string]bool, len(cs.UploadedDocTypes))
		for _, dt := range cs.UploadedDocTypes {
			uploadedSet[dt] = true
		}

		var eligible []string
		for _, sc := range schemes {
			if sc.StateCode != "ALL" && cs.StateCode != "ALL" && sc.StateCode != cs.StateCode {
				continue
			}
			matched := 0
			for _, reqDoc := range sc.RequiredDocs {
				if uploadedSet[reqDoc] {
					matched++
				}
			}
			if matched >= 1 {
				eligible = append(eligible, sc.Slug)
			}
		}

		readyCount, subCount := 0, 0
		for _, a := range appsByCitizen[cs.ID] {
			if a.Status == "ready" {
				readyCount++
			} else if a.Status == "submitted" {
				subCount++
			}
		}

		warnings := cs.ValidationWarnings
		if warnings == nil {
			warnings = []models.ValidationWarning{}
		}
		uploadedTypes := cs.UploadedDocTypes
		if uploadedTypes == nil {
			uploadedTypes = []string{}
		}

		queue = append(queue, models.CSCCitizenQueueItem{
			CitizenID:         cs.ID,
			FullName:          cs.FullName,
			StateCode:         cs.StateCode,
			District:          cs.District,
			DocumentCount:     cs.DocumentCount,
			VerifiedDocCount:  cs.VerifiedDocCount,
			UploadedDocTypes:  uploadedTypes,
			EligibleSchemes:   eligible,
			RiskLevel:         cs.HighestRiskSeverity,
			Warnings:          warnings,
			ReadyApplications: readyCount,
			SubmittedApps:     subCount,
		})
	}

	writeJSON(w, http.StatusOK, models.CSCDashboardResponse{
		KPIs: models.CSCDashboardKPIs{
			TotalCitizens:         len(citizens),
			TotalDocuments:        totalDocs,
			ReadyApplications:     readyTotal,
			SubmittedApplications: submittedTotal,
			HighRiskAlertsCaught:  riskAlerts,
			AvgSecondsSavedPerApp: 720,
		},
		CitizenQueue: queue,
	})
}

// BatchUpload handles POST /api/v1/csc/batch-upload using bounded Go errgroup concurrency (limit 5).
func (h *CSCHandler) BatchUpload(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing auth context", "")
		return
	}
	if claims.Role != "csc_operator" && claims.Role != "admin" {
		writeError(w, http.StatusForbidden, "CSC_ROLE_REQUIRED", "CSC / Jan Seva Kendra operator role required", "")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, (maxDocumentSizeBytes*10)+65536)
	if err := r.ParseMultipartForm(maxDocumentSizeBytes * 10); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_MULTIPART", "Batch upload malformed or exceeds limit", err.Error())
		return
	}

	citizenID := strings.TrimSpace(r.FormValue("citizen_id"))
	if citizenID == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "citizen_id is required", "")
		return
	}

	if _, err := h.Store.GetCitizen(r.Context(), claims, citizenID); err != nil {
		handleStoreErr(w, err)
		return
	}

	fileHeaders := r.MultipartForm.File["files"]
	if len(fileHeaders) == 0 {
		fileHeaders = r.MultipartForm.File["files[]"]
	}
	if len(fileHeaders) == 0 {
		writeError(w, http.StatusBadRequest, "FILES_REQUIRED", "Multipart field 'files' with at least 1 file is required", "")
		return
	}
	if len(fileHeaders) > 10 {
		writeError(w, http.StatusBadRequest, "TOO_MANY_FILES", "Maximum 10 files per batch upload", "")
		return
	}

	autoVerify := strings.EqualFold(r.FormValue("auto_verify"), "true")
	results := make([]models.BatchUploadItemResult, len(fileHeaders))

	// Use errgroup with bounded concurrency (SetLimit(5)) to OCR docs in parallel safely.
	g, ctx := errgroup.WithContext(r.Context())
	g.SetLimit(5)

	for i, fh := range fileHeaders {
		i, fh := i, fh
		g.Go(func() error {
			f, err := fh.Open()
			if err != nil {
				results[i] = models.BatchUploadItemResult{Filename: fh.Filename, Success: false, Error: err.Error()}
				return nil
			}
			defer f.Close()

			data, err := io.ReadAll(io.LimitReader(f, maxDocumentSizeBytes+1))
			if err != nil || len(data) > maxDocumentSizeBytes {
				results[i] = models.BatchUploadItemResult{Filename: fh.Filename, Success: false, Error: "file read failed or exceeds 10MB"}
				return nil
			}

			mimeType := resolveMimeType(fh.Header.Get("Content-Type"), fh.Filename, data)
			doc, _, err := h.DocHandler.ProcessAndSaveDocument(ctx, claims, citizenID, fh.Filename, mimeType, data, "auto", autoVerify)
			if err != nil {
				results[i] = models.BatchUploadItemResult{Filename: fh.Filename, Success: false, Error: err.Error()}
				return nil
			}

			results[i] = models.BatchUploadItemResult{
				Filename: fh.Filename,
				Success:  true,
				Document: doc,
			}
			return nil
		})
	}
	_ = g.Wait()

	updatedCitizen, _ := h.Store.GetCitizen(r.Context(), claims, citizenID)
	writeJSON(w, http.StatusCreated, map[string]any{
		"results": results,
		"citizen": updatedCitizen,
	})
}
