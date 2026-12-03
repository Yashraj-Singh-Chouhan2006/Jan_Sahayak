package agent

import (
	"fmt"
	"strings"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/ocr"
)

// BuildApplicationDraft populates a scheme's official FormSchema using the citizen's
// pre-uploaded Document Vault, profile, and conversational answers, then evaluates rejection risks.
func BuildApplicationDraft(
	citizen *models.Citizen,
	docs []models.CitizenDocument,
	scheme *models.Scheme,
	conv *models.Conversation,
	extraAnswers map[string]any,
	actorUserID string,
	existingApp *models.Application,
) *models.Application {
	formData := make(map[string]any)
	provenance := make(map[string]models.ProvenanceEntry)

	convAnswers := map[string]any{}
	var convID string
	if conv != nil {
		convID = conv.ID
		for k, v := range conv.CollectedAnswers {
			convAnswers[k] = v
		}
	}
	for k, v := range extraAnswers {
		convAnswers[k] = v
	}

	// Preserve manual edits if updating an existing draft.
	if existingApp != nil {
		for k, v := range existingApp.FormData {
			formData[k] = v
		}
		for k, p := range existingApp.FieldProvenance {
			provenance[k] = p
		}
	}

	var missingFields []string
	for _, spec := range scheme.FormSchema {
		if val, prov, ok := resolveFieldValue(spec, citizen, docs, convAnswers); ok {
			formData[spec.Key] = val
			provenance[spec.Key] = prov
		} else if existingVal, exists := formData[spec.Key]; !exists || existingVal == nil || fmt.Sprintf("%v", existingVal) == "" {
			if spec.Required {
				missingFields = append(missingFields, spec.Key)
			}
		}
	}

	risks := evaluateRejectionRisks(citizen, docs, scheme, formData, missingFields)
	riskLevel := highestRejectionSeverity(risks)

	status := "ready"
	if len(missingFields) > 0 || hasMissingDocRisk(risks) {
		status = "draft"
	}

	if existingApp != nil {
		existingApp.FormData = formData
		existingApp.FieldProvenance = provenance
		existingApp.MissingRequiredFields = missingFields
		existingApp.RejectionRisks = risks
		existingApp.RiskLevel = riskLevel
		if existingApp.Status != "submitted" {
			existingApp.Status = status
		}
		if existingApp.PortalState == "" || existingApp.PortalState == "DRAFT" || existingApp.PortalState == "READY_TO_APPLY" {
			if status == "ready" {
				existingApp.PortalState = "READY_TO_APPLY"
			} else {
				existingApp.PortalState = "DRAFT"
			}
		}
		return existingApp
	}

	portalState := "READY_TO_APPLY"
	if status == "draft" {
		portalState = "DRAFT"
	}

	return &models.Application{
		CitizenID:             citizen.ID,
		SchemeID:              scheme.ID,
		SchemeSlug:            scheme.Slug,
		SchemeNameEn:          scheme.NameEn,
		SchemeNameHi:          scheme.NameHi,
		ConversationID:        convID,
		CreatedByUserID:       actorUserID,
		FormData:              formData,
		FieldProvenance:       provenance,
		MissingRequiredFields: missingFields,
		RejectionRisks:        risks,
		RiskLevel:             riskLevel,
		Status:                status,
		PortalState:           portalState,
	}
}

// RecomputeApplicationRisks updates missing fields, risk flags, and ready status after manual preview edits.
func RecomputeApplicationRisks(citizen *models.Citizen, docs []models.CitizenDocument, scheme *models.Scheme, app *models.Application) {
	var missing []string
	for _, spec := range scheme.FormSchema {
		if !spec.Required {
			continue
		}
		val, ok := app.FormData[spec.Key]
		if !ok || val == nil || strings.TrimSpace(fmt.Sprintf("%v", val)) == "" {
			missing = append(missing, spec.Key)
		}
	}
	app.MissingRequiredFields = missing
	app.RejectionRisks = evaluateRejectionRisks(citizen, docs, scheme, app.FormData, missing)
	app.RiskLevel = highestRejectionSeverity(app.RejectionRisks)
	if app.Status != "submitted" {
		if len(missing) == 0 && !hasMissingDocRisk(app.RejectionRisks) {
			app.Status = "ready"
		} else {
			app.Status = "draft"
		}
	}
	if app.PortalState == "" || app.PortalState == "DRAFT" || app.PortalState == "READY_TO_APPLY" {
		if app.Status == "ready" || app.Status == "submitted" {
			app.PortalState = "READY_TO_APPLY"
		} else {
			app.PortalState = "DRAFT"
		}
	}
}

func resolveFieldValue(
	spec models.FormFieldSpec,
	citizen *models.Citizen,
	docs []models.CitizenDocument,
	convAnswers map[string]any,
) (any, models.ProvenanceEntry, bool) {
	candidates := append([]string{spec.Key}, spec.VaultPaths...)

	// 1. Conversational / explicit answers take precedence for dynamic questions.
	for _, k := range candidates {
		if val, ok := convAnswers[k]; ok && isNonEmpty(val) {
			return val, models.ProvenanceEntry{
				Source:     "voice_conversation",
				Confidence: 1.0,
				Verified:   true,
			}, true
		}
	}

	// 2. Citizen top-level fields.
	switch spec.Key {
	case "applicant_name":
		if citizen.FullName != "" {
			prov := citizen.ProfileProvenance["full_name"]
			if prov.Source == "" {
				prov = models.ProvenanceEntry{Source: "citizen_profile", Confidence: 0.95, Verified: true}
			}
			return citizen.FullName, prov, true
		}
	case "state_code":
		if citizen.StateCode != "" {
			return citizen.StateCode, models.ProvenanceEntry{Source: "citizen_profile", Confidence: 0.98, Verified: true}, true
		}
	case "district":
		if citizen.District != "" {
			return citizen.District, models.ProvenanceEntry{Source: "citizen_profile", Confidence: 0.98, Verified: true}, true
		}
	}

	// 3. Citizen merged profile_data.
	for _, k := range candidates {
		if val, ok := citizen.ProfileData[k]; ok && isNonEmpty(val) {
			prov, hasProv := citizen.ProfileProvenance[k]
			if !hasProv || prov.Source == "" {
				prov = models.ProvenanceEntry{Source: "citizen_profile", Confidence: 0.94, Verified: true}
			}
			return val, prov, true
		}
	}

	// 4. Directly inspect uploaded vault documents (prefer verified docs first).
	for _, preferVerified := range []bool{true, false} {
		for _, doc := range docs {
			if doc.IsVerifiedByUser != preferVerified {
				continue
			}
			for _, k := range candidates {
				if val, ok := doc.ExtractedData[k]; ok && isNonEmpty(val) {
					conf := doc.FieldConfidences[k]
					if conf == 0 {
						conf = 0.92
					}
					return val, models.ProvenanceEntry{
						Source:      "vault:" + doc.DocType,
						SourceDocID: doc.ID,
						Confidence:  conf,
						Verified:    doc.IsVerifiedByUser,
					}, true
				}
			}
		}
	}

	return nil, models.ProvenanceEntry{}, false
}

func evaluateRejectionRisks(
	citizen *models.Citizen,
	docs []models.CitizenDocument,
	scheme *models.Scheme,
	formData map[string]any,
	missingFields []string,
) []models.RejectionRisk {
	var risks []models.RejectionRisk

	uploaded := make(map[string]bool)
	for _, d := range docs {
		uploaded[d.DocType] = true
	}

	// 1. Missing required vault documents.
	for _, reqDoc := range scheme.RequiredDocs {
		if !uploaded[reqDoc] {
			risks = append(risks, models.RejectionRisk{
				Code:      "MISSING_REQUIRED_DOCUMENT",
				Severity:  "HIGH",
				Field:     reqDoc,
				MessageEn: fmt.Sprintf("Required document '%s' is not yet uploaded in Citizen Document Vault.", reqDoc),
				MessageHi: fmt.Sprintf("आवश्यक दस्तावेज़ '%s' अभी वॉल्ट में अपलोड नहीं है।", reqDoc),
			})
		}
	}

	// 2. Carry forward OCR expiry, clarity, and cross-document mismatch warnings.
	vaultWarnings := ocr.VerifyVaultConsistency(docs, time.Now().UTC())
	for _, w := range vaultWarnings {
		risks = append(risks, models.RejectionRisk{
			Code:      w.Code,
			Severity:  w.Severity,
			MessageEn: w.MessageEn,
			MessageHi: w.MessageHi,
		})
	}

	// 3. Deterministic scheme rule checks.
	if maxInc, ok := toNumeric(scheme.EligibilityRules["max_annual_income_inr"]); ok && maxInc > 0 {
		if inc, ok := toNumeric(formData["annual_income_inr"]); ok && inc > maxInc {
			risks = append(risks, models.RejectionRisk{
				Code:      "INCOME_EXCEEDS_SCHEME_CAP",
				Severity:  "HIGH",
				Field:     "annual_income_inr",
				MessageEn: fmt.Sprintf("Annual income ₹%.0f exceeds scheme cap of ₹%.0f.", inc, maxInc),
				MessageHi: fmt.Sprintf("वार्षिक आय ₹%.0f योजना की अधिकतम सीमा ₹%.0f से अधिक है।", inc, maxInc),
			})
		}
	}
	if reqGender, ok := scheme.EligibilityRules["required_gender"].(string); ok && reqGender != "" {
		if g, ok := formData["gender"].(string); ok && g != "" && !strings.EqualFold(g, reqGender) {
			risks = append(risks, models.RejectionRisk{
				Code:      "GENDER_CRITERIA_MISMATCH",
				Severity:  "HIGH",
				Field:     "gender",
				MessageEn: fmt.Sprintf("This scheme requires applicant gender '%s' (extracted: '%s').", reqGender, g),
				MessageHi: fmt.Sprintf("यह योजना केवल '%s' आवेदकों के लिए है।", reqGender),
			})
		}
	}
	if reqState, ok := scheme.EligibilityRules["required_state"].(string); ok && reqState != "" && reqState != "ALL" {
		if citizen.StateCode != "" && citizen.StateCode != "ALL" && !strings.EqualFold(citizen.StateCode, reqState) {
			risks = append(risks, models.RejectionRisk{
				Code:      "STATE_DOMICILE_MISMATCH",
				Severity:  "HIGH",
				Field:     "state_code",
				MessageEn: fmt.Sprintf("This state scheme applies to %s residents; citizen state is %s.", reqState, citizen.StateCode),
				MessageHi: fmt.Sprintf("यह योजना %s राज्य के निवासियों के लिए है।", reqState),
			})
		}
	}

	if len(missingFields) > 0 {
		risks = append(risks, models.RejectionRisk{
			Code:      "MISSING_REQUIRED_FIELDS",
			Severity:  "MEDIUM",
			MessageEn: fmt.Sprintf("%d required field(s) still missing: %s", len(missingFields), strings.Join(missingFields, ", ")),
			MessageHi: fmt.Sprintf("%d आवश्यक विवरण अभी अधूरे हैं: %s", len(missingFields), strings.Join(missingFields, ", ")),
		})
	}

	return risks
}

func highestRejectionSeverity(risks []models.RejectionRisk) string {
	highest := "LOW"
	for _, r := range risks {
		if r.Severity == "HIGH" {
			return "HIGH"
		}
		if r.Severity == "MEDIUM" {
			highest = "MEDIUM"
		}
	}
	return highest
}

func hasMissingDocRisk(risks []models.RejectionRisk) bool {
	for _, r := range risks {
		if r.Code == "MISSING_REQUIRED_DOCUMENT" {
			return true
		}
	}
	return false
}

func isNonEmpty(v any) bool {
	if v == nil {
		return false
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s) != ""
	}
	return true
}

func toNumeric(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}
