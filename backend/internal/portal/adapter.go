package portal

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/ocr"
)

var externalAckSafeRe = regexp.MustCompile(`^[A-Za-z0-9/_-]{5,64}$`)

// PreparePortalSessionRequest initiates a citizen-approved portal preparation/assist workflow.
type PreparePortalSessionRequest struct {
	PortalConsent          bool   `json:"portal_consent"`
	RequestedMethod        string `json:"requested_method,omitempty"`
	RuralUrban             string `json:"rural_urban,omitempty"`
	AcknowledgeMediumRisks bool   `json:"acknowledge_medium_risks,omitempty"`
}

// ConfirmSubmissionRequest records real official-portal submission evidence supplied after citizen review.
type ConfirmSubmissionRequest struct {
	FinalReviewApproved      bool           `json:"final_review_approved"`
	ExternalRef              string         `json:"external_ref"`
	PortalName               string         `json:"portal_name"`
	PortalURL                string         `json:"portal_url"`
	AcknowledgementText      string         `json:"acknowledgement_text"`
	StatusVerificationSource string         `json:"status_verification_source"` // e.g. "official_portal_acknowledgement"
	ExtraEvidence            map[string]any `json:"extra_evidence,omitempty"`
}

// PortalValidationReport summarizes field readiness, invalid values, and missing data before opening a portal.
type PortalValidationReport struct {
	Ready              bool     `json:"ready"`
	MissingFields      []string `json:"missing_fields"`
	InvalidFields      []string `json:"invalid_fields"`
	DependencyWarnings []string `json:"dependency_warnings"`
	HighRiskBlockers   []string `json:"high_risk_blockers"`
}

// MappedPortalField represents one non-sensitive or masked value prepared for browser assistance.
type MappedPortalField struct {
	InternalField        string   `json:"internal_field"`
	Value                any      `json:"value,omitempty"`
	PortalLabelHints     []string `json:"portal_label_hints"`
	VerifiedDOMSelectors []string `json:"verified_dom_selectors"`
	InputType            string   `json:"input_type"`
	DependsOn            string   `json:"depends_on,omitempty"`
	HumanGate            string   `json:"human_gate,omitempty"`
	PortalStep           string   `json:"portal_step"`
}

// PortalSessionPlan is handed to the visible Chrome Extension or Playwright Companion.
// SECURITY: It strictly omits unmasked Aadhaar numbers, OTPs, cookies, and raw credentials.
type PortalSessionPlan struct {
	ApplicationID           string                 `json:"application_id"`
	SchemeSlug              string                 `json:"scheme_slug"`
	SchemeNameEn            string                 `json:"scheme_name_en,omitempty"`
	IntegrationMethod       string                 `json:"integration_method"`
	IntegrationStatus       string                 `json:"integration_status"`
	LiveDOMVerified         bool                   `json:"live_dom_verified"`
	OfficialPortalURL       string                 `json:"official_portal_url"`
	ApplicationURL          string                 `json:"application_url"`
	PortalState             string                 `json:"portal_state"`
	Validation              PortalValidationReport `json:"validation"`
	PopulatedFields         []MappedPortalField    `json:"populated_fields"`
	HumanRequiredGates      []string               `json:"human_required_gates"`
	HumanInterventionSteps  []string               `json:"human_intervention_steps"`
	PrivacyNotice           string                 `json:"privacy_notice"`
	FinalReviewRequired     bool                   `json:"final_review_required"`
}

// SchemeApplicationAdapter is the polymorphic contract across Official API, Browser-Assisted, and Guided Handoff.
type SchemeApplicationAdapter interface {
	Method() string
	ValidateForPortal(citizen *models.Citizen, app *models.Application, entry SchemePortalEntry) PortalValidationReport
	PreparePortalSession(ctx context.Context, citizen *models.Citizen, app *models.Application, entry SchemePortalEntry, req PreparePortalSessionRequest) (*PortalSessionPlan, error)
	VerifySubmissionEvidence(entry SchemePortalEntry, req ConfirmSubmissionRequest) error
}

// ResolveAdapter selects the strictly authorized adapter for a scheme registry entry.
func ResolveAdapter(entry SchemePortalEntry) SchemeApplicationAdapter {
	switch entry.IntegrationMethod {
	case MethodOfficialAPI:
		return &OfficialAPIAdapter{}
	case MethodBrowserAssisted:
		return &PMKisanBrowserAdapter{}
	default:
		return &GuidedHandoffAdapter{}
	}
}

// OfficialAPIAdapter handles authorized government API integrations (currently returns explicit unauthorized error
// unless a scheme officially publishes developer API credentials — never uses undocumented endpoints).
type OfficialAPIAdapter struct{}

func (a *OfficialAPIAdapter) Method() string { return MethodOfficialAPI }

func (a *OfficialAPIAdapter) ValidateForPortal(citizen *models.Citizen, app *models.Application, entry SchemePortalEntry) PortalValidationReport {
	return validateCommonPortalFields(citizen, app, entry)
}

func (a *OfficialAPIAdapter) PreparePortalSession(_ context.Context, _ *models.Citizen, _ *models.Application, _ SchemePortalEntry, _ PreparePortalSessionRequest) (*PortalSessionPlan, error) {
	return nil, ErrOfficialAPINotAvail
}

func (a *OfficialAPIAdapter) VerifySubmissionEvidence(entry SchemePortalEntry, req ConfirmSubmissionRequest) error {
	return validateEvidenceCommon(entry, req)
}

// PMKisanBrowserAdapter prepares citizen-controlled visible browser filling for PM-KISAN,
// minimizing PII and halting at CAPTCHA, Aadhaar OTP, Mobile OTP, and Self-Declaration consent.
type PMKisanBrowserAdapter struct{}

func (p *PMKisanBrowserAdapter) Method() string { return MethodBrowserAssisted }

func (p *PMKisanBrowserAdapter) ValidateForPortal(citizen *models.Citizen, app *models.Application, entry SchemePortalEntry) PortalValidationReport {
	report := validateCommonPortalFields(citizen, app, entry)

	// Dependent hierarchy checks for NIC location cascades.
	if app != nil {
		if sub, _ := stringify(app.FormData["sub_district"]); sub != "" && isEmptyVal(app.FormData["district"]) {
			report.DependencyWarnings = append(report.DependencyWarnings, "sub_district requires district to be selected first")
		}
		if blk, _ := stringify(app.FormData["block"]); blk != "" && isEmptyVal(app.FormData["sub_district"]) {
			report.DependencyWarnings = append(report.DependencyWarnings, "block requires sub_district to be selected first")
		}
		if vil, _ := stringify(app.FormData["village"]); vil != "" && isEmptyVal(app.FormData["block"]) {
			report.DependencyWarnings = append(report.DependencyWarnings, "village requires block to be selected first")
		}

		// Domain field format validation before touching the official portal.
		if ifsc, ok := stringify(app.FormData["bank_ifsc"]); ok && !ocr.IsValidIFSC(ifsc) {
			report.InvalidFields = append(report.InvalidFields, "bank_ifsc (expected 11-char RBI IFSC format e.g. SBIN0004321)")
		}
		if areaStr, ok := stringify(app.FormData["land_area_hectares"]); ok {
			if area, err := strconv.ParseFloat(areaStr, 64); err != nil || area <= 0 || area > 500 {
				report.InvalidFields = append(report.InvalidFields, "land_area_hectares (must be a positive hectare value)")
			}
		}
		if excl, hasExcl := app.FormData["family_govt_employee_or_taxpayer"].(bool); hasExcl && excl {
			report.HighRiskBlockers = append(report.HighRiskBlockers, "PM-KISAN exclusion triggered: family govt employee (non-Group D) or income taxpayer")
		}
	}

	report.Ready = len(report.MissingFields) == 0 && len(report.InvalidFields) == 0 && len(report.HighRiskBlockers) == 0
	return report
}

func (p *PMKisanBrowserAdapter) PreparePortalSession(
	_ context.Context,
	citizen *models.Citizen,
	app *models.Application,
	entry SchemePortalEntry,
	req PreparePortalSessionRequest,
) (*PortalSessionPlan, error) {
	if !req.PortalConsent || citizen == nil || !citizen.ConsentGiven {
		return nil, ErrPortalConsentReq
	}
	if app == nil {
		return nil, fmt.Errorf("application draft is required")
	}

	validation := p.ValidateForPortal(citizen, app, entry)
	if len(validation.HighRiskBlockers) > 0 {
		return &PortalSessionPlan{
			ApplicationID:     app.ID,
			SchemeSlug:        entry.SchemeID,
			IntegrationMethod: entry.IntegrationMethod,
			IntegrationStatus: entry.IntegrationStatus,
			LiveDOMVerified:   entry.LiveDOMVerified,
			OfficialPortalURL: entry.OfficialPortalURL,
			ApplicationURL:    entry.ApplicationURL,
			PortalState:       StateFailed,
			Validation:        validation,
		}, fmt.Errorf("portal preparation blocked: %s", strings.Join(validation.HighRiskBlockers, "; "))
	}

	mapped := make([]MappedPortalField, 0, len(entry.FieldMappings))
	for _, fm := range entry.FieldMappings {
		if fm.InputType == "human_only" {
			// Explicitly emit human gate descriptors with nil value (PII minimization: no raw Aadhaar/OTP/consent).
			mapped = append(mapped, MappedPortalField{
				InternalField:        fm.InternalField,
				Value:                nil,
				PortalLabelHints:     fm.PortalLabelHints,
				VerifiedDOMSelectors: fm.VerifiedDOMSelectors,
				InputType:            fm.InputType,
				DependsOn:            fm.DependsOn,
				HumanGate:            fm.HumanGate,
				PortalStep:           fm.PortalStep,
			})
			continue
		}

		var val any
		switch fm.InternalField {
		case "rural_urban":
			if req.RuralUrban != "" {
				val = req.RuralUrban
			} else {
				val = app.FormData[fm.InternalField]
			}
		case "mobile_number":
			rawMob, ok := stringify(app.FormData["mobile_number"])
			if !ok {
				rawMob = citizen.Phone
			}
			if normMob := normalizeIndian10DigitMobile(rawMob); normMob != "" {
				val = normMob
			}
		case "state_code":
			rawSt, ok := stringify(app.FormData["state_code"])
			if !ok {
				rawSt = citizen.StateCode
			}
			if resolved := resolvePMKisanStateOption(rawSt); resolved != "" {
				val = resolved
			}
		default:
			val = app.FormData[fm.InternalField]
			if isEmptyVal(val) {
				switch fm.InternalField {
				case "applicant_name":
					val = app.FormData["full_name"]
				case "bank_ifsc":
					val = app.FormData["ifsc_code"]
				case "bank_account_no":
					val = app.FormData["account_number"]
				case "caste_category":
					val = app.FormData["category"]
				}
			}
			if isEmptyVal(val) && citizen.ProfileData != nil {
				val = citizen.ProfileData[fm.InternalField]
				if isEmptyVal(val) {
					switch fm.InternalField {
					case "applicant_name":
						val = citizen.ProfileData["full_name"]
					case "bank_ifsc":
						val = citizen.ProfileData["ifsc_code"]
					case "bank_account_no":
						val = citizen.ProfileData["account_number"]
					case "caste_category":
						val = citizen.ProfileData["category"]
					}
				}
			}
			if isEmptyVal(val) {
				switch fm.InternalField {
				case "applicant_name":
					if citizen.FullName != "" {
						val = citizen.FullName
					}
				case "district":
					if citizen.District != "" {
						val = citizen.District
					}
				}
			}
		}
		if strVal, ok := val.(string); ok && fm.InternalField != "bank_account_no" {
			val = ocr.MaskAadhaarString(strVal)
		}
		mapped = append(mapped, MappedPortalField{
			InternalField:        fm.InternalField,
			Value:                val,
			PortalLabelHints:     fm.PortalLabelHints,
			VerifiedDOMSelectors: fm.VerifiedDOMSelectors,
			InputType:            fm.InputType,
			DependsOn:            fm.DependsOn,
			HumanGate:            fm.HumanGate,
			PortalStep:           fm.PortalStep,
		})
	}

	return &PortalSessionPlan{
		ApplicationID:          app.ID,
		SchemeSlug:             entry.SchemeID,
		IntegrationMethod:      entry.IntegrationMethod,
		IntegrationStatus:      entry.IntegrationStatus,
		LiveDOMVerified:        entry.LiveDOMVerified,
		OfficialPortalURL:      entry.OfficialPortalURL,
		ApplicationURL:         entry.ApplicationURL,
		PortalState:            StatePortalOpened,
		Validation:             validation,
		PopulatedFields:        mapped,
		HumanRequiredGates:     entry.AuthenticationRequirements,
		HumanInterventionSteps: entry.HumanInterventionSteps,
		PrivacyNotice:          "PII Minimization Active: Raw 12-digit Aadhaar, OTPs, CAPTCHA, and Self-Declaration consent must be entered directly by the citizen in the visible official portal browser tab. JanSahayak stores zero government-portal cookies or passwords.",
		FinalReviewRequired:    true,
	}, nil
}

func (p *PMKisanBrowserAdapter) VerifySubmissionEvidence(entry SchemePortalEntry, req ConfirmSubmissionRequest) error {
	return validateEvidenceCommon(entry, req)
}

// GuidedHandoffAdapter handles schemes without verified browser scripts or authorized APIs.
type GuidedHandoffAdapter struct{}

func (g *GuidedHandoffAdapter) Method() string { return MethodGuidedHandoff }

func (g *GuidedHandoffAdapter) ValidateForPortal(citizen *models.Citizen, app *models.Application, entry SchemePortalEntry) PortalValidationReport {
	return validateCommonPortalFields(citizen, app, entry)
}

func (g *GuidedHandoffAdapter) PreparePortalSession(
	_ context.Context,
	citizen *models.Citizen,
	app *models.Application,
	entry SchemePortalEntry,
	req PreparePortalSessionRequest,
) (*PortalSessionPlan, error) {
	if !req.PortalConsent || citizen == nil || !citizen.ConsentGiven {
		return nil, ErrPortalConsentReq
	}
	validation := g.ValidateForPortal(citizen, app, entry)
	return &PortalSessionPlan{
		ApplicationID:          app.ID,
		SchemeSlug:             entry.SchemeID,
		IntegrationMethod:      MethodGuidedHandoff,
		IntegrationStatus:      entry.IntegrationStatus,
		LiveDOMVerified:        false,
		OfficialPortalURL:      entry.OfficialPortalURL,
		ApplicationURL:         entry.ApplicationURL,
		PortalState:            StatePortalOpened,
		Validation:             validation,
		PopulatedFields:        []MappedPortalField{},
		HumanRequiredGates:     entry.AuthenticationRequirements,
		HumanInterventionSteps: entry.HumanInterventionSteps,
		PrivacyNotice:          "Guided Official Handoff Only: Download your local verified PDF packet and submit directly on the official scheme website.",
		FinalReviewRequired:    true,
	}, nil
}

func (g *GuidedHandoffAdapter) VerifySubmissionEvidence(entry SchemePortalEntry, req ConfirmSubmissionRequest) error {
	return validateEvidenceCommon(entry, req)
}

func validateCommonPortalFields(citizen *models.Citizen, app *models.Application, entry SchemePortalEntry) PortalValidationReport {
	report := PortalValidationReport{}
	if app == nil {
		report.HighRiskBlockers = append(report.HighRiskBlockers, "application draft is missing")
		return report
	}
	for _, r := range app.RejectionRisks {
		if r.Severity == "HIGH" {
			report.HighRiskBlockers = append(report.HighRiskBlockers, r.Code+": "+r.MessageEn)
		}
	}
	for _, reqField := range entry.RequiredFields {
		if isEmptyVal(app.FormData[reqField]) {
			report.MissingFields = append(report.MissingFields, reqField)
		}
	}
	if citizen == nil || !citizen.ConsentGiven {
		report.HighRiskBlockers = append(report.HighRiskBlockers, "citizen consent_given is false")
	}
	report.Ready = len(report.MissingFields) == 0 && len(report.InvalidFields) == 0 && len(report.HighRiskBlockers) == 0
	return report
}

func validateEvidenceCommon(entry SchemePortalEntry, req ConfirmSubmissionRequest) error {
	if !req.FinalReviewApproved {
		return fmt.Errorf("%w: citizen final_review_approved must be true", ErrOfficialEvidenceReq)
	}
	extRef := strings.TrimSpace(req.ExternalRef)
	if extRef == "" || !externalAckSafeRe.MatchString(extRef) {
		return fmt.Errorf("%w: valid external_ref (5-64 alphanumeric/slash/dash chars) is required", ErrOfficialEvidenceReq)
	}
	// Strictly forbid passing JanSahayak's internal local packet reference or simulated IDs as official portal acknowledgement!
	lowRef := strings.ToLower(extRef)
	if strings.HasPrefix(strings.ToUpper(extRef), "JS-") || strings.Contains(lowRef, "mock") || strings.Contains(lowRef, "demo") || strings.Contains(lowRef, "simulated") {
		return fmt.Errorf("%w: internal JanSahayak tracking refs or simulated IDs cannot be marked as official portal submissions", ErrOfficialEvidenceReq)
	}
	src := strings.TrimSpace(req.StatusVerificationSource)
	if src == "" || strings.Contains(strings.ToLower(src), "local") || strings.Contains(strings.ToLower(src), "simulated") {
		return fmt.Errorf("%w: status_verification_source must come from official portal acknowledgement or status check", ErrOfficialEvidenceReq)
	}
	if strings.TrimSpace(req.AcknowledgementText) == "" {
		return fmt.Errorf("%w: non-empty portal acknowledgement_text evidence is required", ErrOfficialEvidenceReq)
	}
	if strings.TrimSpace(req.PortalURL) == "" {
		return fmt.Errorf("%w: official portal_url is required", ErrOfficialEvidenceReq)
	}
	_ = entry
	return nil
}

func isEmptyVal(v any) bool {
	if v == nil {
		return true
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s) == ""
	}
	return false
}

func stringify(v any) (string, bool) {
	if v == nil {
		return "", false
	}
	s := strings.TrimSpace(fmt.Sprintf("%v", v))
	if s == "" || s == "<nil>" {
		return "", false
	}
	return s, true
}

func normalizeIndian10DigitMobile(raw string) string {
	var digits strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	s := digits.String()
	if len(s) >= 10 {
		return s[len(s)-10:]
	}
	return ""
}

// resolvePMKisanStateOption normalizes ISO 2-letter codes or full names to exact uppercase labels present in
// verified live #ContentPlaceHolder1_DropDownState on https://pmkisan.gov.in/RegistrationFormupdated.aspx.
func resolvePMKisanStateOption(raw string) string {
	key := strings.ToUpper(strings.TrimSpace(raw))
	if key == "" || key == "ALL" {
		return ""
	}
	codeToOption := map[string]string{
		"AN": "ANDAMAN AND NICOBAR ISLANDS",
		"AP": "ANDHRA PRADESH",
		"AR": "ARUNACHAL PRADESH",
		"AS": "ASSAM",
		"BR": "BIHAR",
		"CH": "CHANDIGARH",
		"CG": "CHHATTISGARH",
		"CT": "CHHATTISGARH",
		"DL": "DELHI",
		"GA": "GOA",
		"GJ": "GUJARAT",
		"HR": "HARYANA",
		"HP": "HIMACHAL PRADESH",
		"JK": "JAMMU AND KASHMIR",
		"JH": "JHARKHAND",
		"KA": "KARNATAKA",
		"KL": "KERALA",
		"LA": "LADAKH",
		"LD": "LAKSHADWEEP",
		"MP": "MADHYA PRADESH",
		"MH": "MAHARASHTRA",
		"MN": "MANIPUR",
		"ML": "MEGHALAYA",
		"MZ": "MIZORAM",
		"NL": "NAGALAND",
		"OD": "ODISHA",
		"OR": "ODISHA",
		"PY": "PUDUCHERRY",
		"PB": "PUNJAB",
		"RJ": "RAJASTHAN",
		"SK": "SIKKIM",
		"TN": "TAMIL NADU",
		"TG": "TELANGANA",
		"TS": "TELANGANA",
		"DN": "THE DADRA AND NAGAR HAVELI AND DAMAN AND DIU",
		"DD": "THE DADRA AND NAGAR HAVELI AND DAMAN AND DIU",
		"DH": "THE DADRA AND NAGAR HAVELI AND DAMAN AND DIU",
		"TR": "TRIPURA",
		"UP": "UTTAR PRADESH",
		"UK": "UTTARAKHAND",
		"UT": "UTTARAKHAND",
		"WB": "WEST BENGAL",
	}
	if mapped, ok := codeToOption[key]; ok {
		return mapped
	}
	return key
}
