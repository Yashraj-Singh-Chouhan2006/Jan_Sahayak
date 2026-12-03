package pdf

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/go-pdf/fpdf"
)

// RenderApplicationSummary renders a clean, printable PDF packet for a citizen's auto-filled application.
func RenderApplicationSummary(citizen *models.Citizen, scheme *models.Scheme, app *models.Application) ([]byte, error) {
	doc := fpdf.New("P", "mm", "A4", "")
	doc.SetMargins(15, 15, 15)
	doc.AddPage()

	// Header Banner
	doc.SetFillColor(18, 74, 128)
	doc.Rect(15, 15, 180, 22, "F")
	doc.SetTextColor(255, 255, 255)
	doc.SetFont("Helvetica", "B", 15)
	doc.SetXY(20, 18)
	doc.Cell(170, 8, "JanSahayak - Ready-to-File Application Packet")
	doc.SetFont("Helvetica", "", 9.5)
	doc.SetXY(20, 27)
	doc.Cell(170, 5, fmt.Sprintf("Scheme: %s (%s) | Packet Status: %s", scheme.NameEn, scheme.Slug, strings.ToUpper(app.Status)))

	doc.SetTextColor(160, 65, 0)
	doc.SetXY(15, 40)
	doc.SetFont("Helvetica", "B", 8.5)
	doc.Cell(180, 5, "NOTICE: Locally prepared packet ONLY. File on the official scheme portal using your verified details below.")

	doc.SetTextColor(30, 30, 30)
	doc.SetXY(15, 47)
	doc.SetFont("Helvetica", "B", 11)
	doc.Cell(90, 6, fmt.Sprintf("Applicant: %s (%s, %s)", citizen.FullName, citizen.District, citizen.StateCode))
	doc.Cell(90, 6, fmt.Sprintf("Risk Level: %s", app.RiskLevel))
	doc.Ln(7)

	if app.TrackingRef != "" {
		doc.SetFont("Helvetica", "B", 10)
		doc.Cell(180, 6, fmt.Sprintf("Local Packet Ref: %s | Generated: %s", app.TrackingRef, time.Now().UTC().Format("2006-01-02 15:04 UTC")))
		doc.Ln(8)
	} else {
		doc.SetFont("Helvetica", "", 10)
		doc.Cell(180, 6, fmt.Sprintf("Application Draft ID: %s | Generated: %s", app.ID, time.Now().UTC().Format("2006-01-02 15:04 UTC")))
		doc.Ln(8)
	}

	// Auto-Filled Fields Table
	doc.SetFont("Helvetica", "B", 11)
	doc.SetFillColor(235, 241, 248)
	doc.CellFormat(60, 8, "Form Field", "1", 0, "L", true, 0, "")
	doc.CellFormat(75, 8, "Auto-Filled Value", "1", 0, "L", true, 0, "")
	doc.CellFormat(45, 8, "Vault Provenance", "1", 1, "L", true, 0, "")

	keys := make([]string, 0, len(app.FormData))
	for k := range app.FormData {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	doc.SetFont("Helvetica", "", 9.5)
	for _, k := range keys {
		val := fmt.Sprintf("%v", app.FormData[k])
		prov := app.FieldProvenance[k]
		provLabel := prov.Source
		if provLabel == "" {
			provLabel = "manual"
		}
		if prov.Confidence > 0 {
			provLabel = fmt.Sprintf("%s (%.0f%%)", provLabel, prov.Confidence*100)
		}
		doc.CellFormat(60, 7, truncateASCII(k, 32), "1", 0, "L", false, 0, "")
		doc.CellFormat(75, 7, truncateASCII(val, 40), "1", 0, "L", false, 0, "")
		doc.CellFormat(45, 7, truncateASCII(provLabel, 24), "1", 1, "L", false, 0, "")
	}

	if len(app.RejectionRisks) > 0 {
		doc.Ln(6)
		doc.SetFont("Helvetica", "B", 11)
		doc.SetTextColor(175, 35, 35)
		doc.Cell(180, 7, "Pre-Submission Rejection Risks Flagged:")
		doc.Ln(7)
		doc.SetFont("Helvetica", "", 9.5)
		doc.SetTextColor(40, 40, 40)
		for _, r := range app.RejectionRisks {
			doc.MultiCell(180, 5, fmt.Sprintf("- [%s] %s: %s", r.Severity, r.Code, truncateASCII(r.MessageEn, 140)), "", "L", false)
		}
	}

	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		return nil, fmt.Errorf("render pdf: %w", err)
	}
	return buf.Bytes(), nil
}

func truncateASCII(s string, max int) string {
	// Keep standard Latin/ASCII characters cleanly for core Helvetica font rendering.
	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r <= 126 {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	out := strings.TrimSpace(b.String())
	if len(out) > max {
		return out[:max-3] + "..."
	}
	return out
}
