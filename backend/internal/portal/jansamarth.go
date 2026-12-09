package portal

import (
	"context"
	"fmt"
	"strings"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/ocr"
)

const (
	PortalFamilyPMKisan    = "pmkisan"
	PortalFamilyJanSamarth = "jansamarth"
)

// JanSamarthBrowserAdapter prepares scheme-aware, provenance-tracked portal plans
// for official JanSamarth schemes (PMMY, PM SVANidhi, PMEGP, KCC, AIF, Startup, Skill Loan).
// Raw PII, OTP, CAPTCHA, eKYC, PAN verification, Consent, and final submission strictly remain manual.
type JanSamarthBrowserAdapter struct{}

func (j *JanSamarthBrowserAdapter) Method() string { return MethodBrowserAssisted }

func (j *JanSamarthBrowserAdapter) ValidateForPortal(citizen *models.Citizen, app *models.Application, entry SchemePortalEntry) PortalValidationReport {
	report := validateCommonPortalFields(citizen, app, entry)
	if app != nil {
		if ifsc, ok := stringify(app.FormData["bank_ifsc"]); ok && !ocr.IsValidIFSC(ifsc) {
			report.InvalidFields = append(report.InvalidFields, "bank_ifsc (expected 11-char RBI IFSC format)")
		}
		if projStr, ok := stringify(app.FormData["estimated_project_cost_inr"]); ok {
			var cost float64
			if _, err := fmt.Sscanf(projStr, "%f", &cost); err != nil || cost < 0 {
				report.InvalidFields = append(report.InvalidFields, "estimated_project_cost_inr (must be numeric)")
			}
		}
	}
	report.Ready = len(report.MissingFields) == 0 && len(report.InvalidFields) == 0 && len(report.HighRiskBlockers) == 0
	return report
}

func (j *JanSamarthBrowserAdapter) PreparePortalSession(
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

	validation := j.ValidateForPortal(citizen, app, entry)
	mapped := make([]MappedPortalField, 0, len(entry.FieldMappings))

	for _, fm := range entry.FieldMappings {
		if fm.InputType == "human_only" {
			mapped = append(mapped, MappedPortalField{
				InternalField:        fm.InternalField,
				Value:                nil,
				PortalLabelHints:     fm.PortalLabelHints,
				VerifiedDOMSelectors: fm.VerifiedDOMSelectors,
				InputType:            fm.InputType,
				DependsOn:            fm.DependsOn,
				HumanGate:            fm.HumanGate,
				PortalStep:           fm.PortalStep,
				Source:               "human_required_gate",
				SourceType:           "human_gate",
				Verified:             false,
				Confidence:           1.0,
			})
			continue
		}

		val, src, srcType, verified, conf := resolveJanSamarthFact(fm.InternalField, citizen, app)
		if strVal, ok := val.(string); ok && fm.InternalField != "bank_account_no" {
			val = ocr.MaskAadhaarString(strVal)
		}

		// Strictly withhold unverified OCR extractions from automatic browser population.
		if val != nil && !verified {
			mapped = append(mapped, MappedPortalField{
				InternalField:        fm.InternalField,
				Value:                nil,
				PortalLabelHints:     fm.PortalLabelHints,
				VerifiedDOMSelectors: fm.VerifiedDOMSelectors,
				InputType:            fm.InputType,
				DependsOn:            fm.DependsOn,
				HumanGate:            fm.HumanGate,
				PortalStep:           fm.PortalStep,
				Source:               src,
				SourceType:           "unverified_ocr",
				Verified:             false,
				Confidence:           conf,
			})
			continue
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
			Source:               src,
			SourceType:           srcType,
			Verified:             verified,
			Confidence:           conf,
		})
	}

	return &PortalSessionPlan{
		ApplicationID:          app.ID,
		SchemeSlug:             entry.SchemeID,
		SchemeNameEn:           entry.SchemeNameEn,
		PortalFamily:           PortalFamilyJanSamarth,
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
		PrivacyNotice:          "JanSamarth Privacy Guard Active: Only citizen-verified profile/application fields are prepared for public eligibility steps. Mobile/Email OTP, CAPTCHA, PAN/Aadhaar eKYC, Consent, and Loan Submission strictly remain manual.",
		FinalReviewRequired:    true,
		CitizenProfile:         BuildSafeCitizenProfile(citizen, app),
	}, nil
}

func (j *JanSamarthBrowserAdapter) VerifySubmissionEvidence(entry SchemePortalEntry, req ConfirmSubmissionRequest) error {
	return validateEvidenceCommon(entry, req)
}

func resolveJanSamarthFact(field string, citizen *models.Citizen, app *models.Application) (any, string, string, bool, float64) {
	if app != nil && app.FormData != nil {
		if v, ok := app.FormData[field]; ok && !isEmptyVal(v) {
			if prov, has := app.FieldProvenance[field]; has {
				srcType := "verified_user_input"
				if strings.HasPrefix(prov.Source, "vault:") && !prov.Verified {
					srcType = "unverified_ocr"
				} else if strings.HasPrefix(prov.Source, "vault:") {
					srcType = "verified_document"
				} else if strings.Contains(prov.Source, "citizen_profile") {
					srcType = "user_profile"
				}
				return v, prov.Source, srcType, prov.Verified, prov.Confidence
			}
			return v, "application.form_data." + field, "user_input", true, 0.94
		}
	}

	if citizen != nil && citizen.ProfileData != nil {
		aliasKeys := []string{field}
		switch field {
		case "social_category":
			aliasKeys = append(aliasKeys, "caste_category", "category")
		case "urban_rural":
			aliasKeys = append(aliasKeys, "rural_urban", "location_type")
		case "business_nature":
			aliasKeys = append(aliasKeys, "business_type", "business_activity")
		case "estimated_project_cost_inr":
			aliasKeys = append(aliasKeys, "requested_loan_amount_inr")
		case "applicant_name":
			aliasKeys = append(aliasKeys, "full_name")
		}
		for _, k := range aliasKeys {
			if v, ok := citizen.ProfileData[k]; ok && !isEmptyVal(v) {
				if prov, has := citizen.ProfileProvenance[k]; has {
					return v, prov.Source, "user_profile", prov.Verified, prov.Confidence
				}
				return v, "user_profile." + k, "user_profile", true, 0.95
			}
		}
	}

	if citizen != nil {
		switch field {
		case "applicant_name":
			if citizen.FullName != "" {
				return citizen.FullName, "user_profile.full_name", "user_profile", true, 0.98
			}
		case "mobile_number":
			if mob := normalizeIndian10DigitMobile(citizen.Phone); mob != "" {
				return mob, "user_profile.phone", "user_profile", true, 0.98
			}
		case "state_code":
			if citizen.StateCode != "" && citizen.StateCode != "ALL" {
				return resolvePMKisanStateOption(citizen.StateCode), "user_profile.state_code", "user_profile", true, 0.98
			}
		case "district":
			if citizen.District != "" {
				return citizen.District, "user_profile.district", "user_profile", true, 0.96
			}
		}
	}

	return nil, "", "", false, 0
}

var janSamarthAliasMap = map[string]string{
	"pmmy":                      "pm-mudra",
	"mudra":                     "pm-mudra",
	"pradhan-mantri-mudra":      "pm-mudra",
	"svanidhi":                  "pm-svanidhi",
	"pm-svanidhi":               "pm-svanidhi",
	"street-vendors":            "pm-svanidhi",
	"pmegp":                     "pmegp",
	"kcc":                       "kcc",
	"kisan-credit-card":         "kcc",
	"aif":                       "aif",
	"agri-infra":                "aif",
	"agri-infrastructure-fund":  "aif",
	"startup":                   "startup-india",
	"startup-india":             "startup-india",
	"standup-india":             "startup-india",
	"skill-loan":                "skill-loan",
}

func janSamarthRegistryEntries() map[string]SchemePortalEntry {
	commonAuth := []string{"CAPTCHA_HUMAN", "MOBILE_OR_EMAIL_OTP", "AADHAAR_PAN_EKYC", "EXPLICIT_BORROWER_CONSENT"}
	commonSteps := []string{
		"Complete public scheme eligibility inputs on JanSamarth (pre-filled safely by JanSahayak where verified profile data exists).",
		"Supply any missing financial/business inputs such as Estimated Project Cost or Own Source Investment.",
		"When redirected to /login or /register, solve CAPTCHA and verify Mobile/Email OTP manually.",
		"Complete Aadhaar/PAN KYC and explicitly review loan terms before borrower submission.",
	}

	return map[string]SchemePortalEntry{
		"pm-mudra": {
			SchemeID:          "pm-mudra",
			SchemeNameEn:      "Pradhan Mantri MUDRA Yojana (PMMY)",
			PortalFamily:      PortalFamilyJanSamarth,
			OfficialPortalURL: "https://www.jansamarth.in/home",
			ApplicationURL:    "https://www.jansamarth.in/home",
			IntegrationMethod: MethodBrowserAssisted,
			RequiredFields: []string{
				"business_activity_status", "business_nature", "gender", "social_category",
				"urban_rural", "applicant_constitution", "estimated_project_cost_inr", "own_contribution_inr",
			},
			OptionalFields: []string{"passed_class_8", "edp_training_completed", "ex_serviceman_or_ph", "ner_hilly_region", "mudra_tarun_repaid", "applicant_name", "mobile_number"},
			FieldMappings: []FieldMappingSpec{
				{InternalField: "business_activity_status", PortalLabelHints: []string{"type of business activity", "New", "Existing"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "passed_class_8", PortalLabelHints: []string{"passed class 8"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "edp_training_completed", PortalLabelHints: []string{"undergone EDP training"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "business_nature", PortalLabelHints: []string{"nature of your business", "Manufacturing", "Business/Service", "Trading"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "gender", PortalLabelHints: []string{"Select your gender", "Male", "Female"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "social_category", PortalLabelHints: []string{"Select your social category", "General", "OBC", "SC/ST", "Minority"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "ex_serviceman_or_ph", PortalLabelHints: []string{"Ex-serviceman or Physically handicapped"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "ner_hilly_region", PortalLabelHints: []string{"North East Region", "Hilly Areas", "Tribal Areas"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "mudra_tarun_repaid", PortalLabelHints: []string{"Tarun", "Mudra scheme"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "urban_rural", PortalLabelHints: []string{"Select your location", "Urban", "Rural"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "applicant_constitution", PortalLabelHints: []string{"Select Type of Applicant/Beneficiary", "Individual", "Proprietorship", "Non-Individual"}, InputType: "custom_dropdown", PortalStep: "eligibility_assessment"},
				{InternalField: "estimated_project_cost_inr", PortalLabelHints: []string{"Enter estimated project cost"}, InputType: "currency", PortalStep: "eligibility_assessment"},
				{InternalField: "own_contribution_inr", PortalLabelHints: []string{"invest from your own source"}, InputType: "currency", PortalStep: "eligibility_assessment"},
				{InternalField: "portal_login_captcha", PortalLabelHints: []string{"Enter Captcha"}, InputType: "human_only", HumanGate: "CAPTCHA", PortalStep: "auth_gate"},
			},
			DocumentRequirements:       []string{"aadhaar", "pan", "bank_passbook"},
			AuthenticationRequirements: commonAuth,
			HumanInterventionSteps:     commonSteps,
			SubmissionVerification:     "manual_portal_receipt_entry",
			IntegrationStatus:          IntegrationStatusStage1Verified,
			LiveDOMVerified:            true,
			LastVerifiedAt:             "2026-12-07 (Live JanSamarth Business Activity -> PMMY public eligibility journey verified; post-login application gated by Captcha + OTP)",
			TermsSummary:               "JanSamarth public eligibility assessment + user-controlled OTP/KYC login.",
		},
		"pm-svanidhi": {
			SchemeID:          "pm-svanidhi",
			SchemeNameEn:      "PM SVANidhi (Loan for Street Vendors)",
			PortalFamily:      PortalFamilyJanSamarth,
			OfficialPortalURL: "https://www.jansamarth.in/home",
			ApplicationURL:    "https://www.jansamarth.in/home",
			IntegrationMethod: MethodBrowserAssisted,
			RequiredFields:    []string{"social_category", "gender", "requested_loan_amount_inr"},
			FieldMappings: []FieldMappingSpec{
				{InternalField: "social_category", PortalLabelHints: []string{"social category", "Can we know your social category"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "gender", PortalLabelHints: []string{"What is your Gender", "gender"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "requested_loan_amount_inr", PortalLabelHints: []string{"loan", "INR", "amount"}, InputType: "currency", PortalStep: "eligibility_assessment"},
				{InternalField: "portal_login_captcha", PortalLabelHints: []string{"Enter Captcha"}, InputType: "human_only", HumanGate: "CAPTCHA", PortalStep: "auth_gate"},
			},
			DocumentRequirements:       []string{"aadhaar", "bank_passbook"},
			AuthenticationRequirements: commonAuth,
			HumanInterventionSteps:     commonSteps,
			SubmissionVerification:     "manual_portal_receipt_entry",
			IntegrationStatus:          IntegrationStatusStage1Verified,
			LiveDOMVerified:            true,
			LastVerifiedAt:             "2026-12-07 (Live JanSamarth Business Activity -> Loan for Street Vendors eligibility journey verified)",
			TermsSummary:               "JanSamarth street vendor public assessment + manual OTP/COV verification.",
		},
		"pmegp": {
			SchemeID:          "pmegp",
			SchemeNameEn:      "Prime Minister's Employment Generation Programme (PMEGP)",
			PortalFamily:      PortalFamilyJanSamarth,
			OfficialPortalURL: "https://www.jansamarth.in/home",
			ApplicationURL:    "https://www.jansamarth.in/home",
			IntegrationMethod: MethodBrowserAssisted,
			RequiredFields:    []string{"business_activity_status", "business_nature", "gender", "social_category", "urban_rural", "applicant_constitution", "estimated_project_cost_inr", "own_contribution_inr"},
			FieldMappings: []FieldMappingSpec{
				{InternalField: "business_activity_status", PortalLabelHints: []string{"type of business activity"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "passed_class_8", PortalLabelHints: []string{"passed class 8"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "edp_training_completed", PortalLabelHints: []string{"undergone EDP training"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "business_nature", PortalLabelHints: []string{"nature of your business"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "gender", PortalLabelHints: []string{"Select your gender"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "social_category", PortalLabelHints: []string{"Select your social category"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "urban_rural", PortalLabelHints: []string{"Select your location"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "applicant_constitution", PortalLabelHints: []string{"Type of Applicant"}, InputType: "custom_dropdown", PortalStep: "eligibility_assessment"},
				{InternalField: "estimated_project_cost_inr", PortalLabelHints: []string{"estimated project cost"}, InputType: "currency", PortalStep: "eligibility_assessment"},
				{InternalField: "own_contribution_inr", PortalLabelHints: []string{"invest from your own source"}, InputType: "currency", PortalStep: "eligibility_assessment"},
			},
			DocumentRequirements:       []string{"aadhaar", "pan", "bank_passbook"},
			AuthenticationRequirements: commonAuth,
			HumanInterventionSteps:     commonSteps,
			SubmissionVerification:     "manual_portal_receipt_entry",
			IntegrationStatus:          IntegrationStatusStage1Verified,
			LiveDOMVerified:            true,
			LastVerifiedAt:             "2026-12-07 (Live JanSamarth Business Activity -> Other Business Loan eligibility journey verified)",
			TermsSummary:               "JanSamarth public eligibility assessment + manual login/OTP.",
		},
		"kcc": {
			SchemeID:          "kcc",
			SchemeNameEn:      "Agri Loan - Kisan Credit Card (KCC)",
			PortalFamily:      PortalFamilyJanSamarth,
			OfficialPortalURL: "https://www.jansamarth.in/home",
			ApplicationURL:    "https://www.jansamarth.in/home",
			IntegrationMethod: MethodBrowserAssisted,
			RequiredFields:    []string{"kcc_facility_type", "state_code", "district"},
			FieldMappings: []FieldMappingSpec{
				{InternalField: "kcc_facility_type", PortalLabelHints: []string{"KCC Crop Loan", "KCC Fisheries"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "state_code", PortalLabelHints: []string{"State"}, InputType: "custom_dropdown", DependsOn: "kcc_facility_type", PortalStep: "eligibility_assessment"},
				{InternalField: "district", PortalLabelHints: []string{"District"}, InputType: "custom_dropdown", DependsOn: "state_code", PortalStep: "eligibility_assessment"},
			},
			DocumentRequirements:       []string{"aadhaar", "land_record", "bank_passbook"},
			AuthenticationRequirements: commonAuth,
			HumanInterventionSteps:     commonSteps,
			SubmissionVerification:     "manual_portal_receipt_entry",
			IntegrationStatus:          IntegrationStatusStage1Verified,
			LiveDOMVerified:            true,
			LastVerifiedAt:             "2026-12-07 (Live JanSamarth Agri Loan KCC Crop Loan State->District custom dropdowns verified)",
			TermsSummary:               "JanSamarth KCC public eligibility assessment + manual OTP/land KYC.",
		},
		"aif": {
			SchemeID:          "aif",
			SchemeNameEn:      "Agriculture Infrastructure Fund (AIF)",
			PortalFamily:      PortalFamilyJanSamarth,
			OfficialPortalURL: "https://www.jansamarth.in/home",
			ApplicationURL:    "https://www.jansamarth.in/home",
			IntegrationMethod: MethodBrowserAssisted,
			RequiredFields:    []string{"applicant_constitution", "gender", "social_category", "ner_hilly_region", "aif_purpose", "estimated_project_cost_inr", "own_contribution_inr"},
			FieldMappings: []FieldMappingSpec{
				{InternalField: "applicant_constitution", PortalLabelHints: []string{"Select constitution of Business"}, InputType: "custom_dropdown", PortalStep: "eligibility_assessment"},
				{InternalField: "gender", PortalLabelHints: []string{"Choose your gender"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "social_category", PortalLabelHints: []string{"Select your social category"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "ner_hilly_region", PortalLabelHints: []string{"Northeast Region", "Hilly Areas"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "aif_purpose", PortalLabelHints: []string{"purpose for your loan", "Storage Infrastructure"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "estimated_project_cost_inr", PortalLabelHints: []string{"estimated project cost", "INR"}, InputType: "currency", PortalStep: "eligibility_assessment"},
				{InternalField: "own_contribution_inr", PortalLabelHints: []string{"own source", "INR"}, InputType: "currency", PortalStep: "eligibility_assessment"},
			},
			DocumentRequirements:       []string{"aadhaar", "pan", "land_record", "bank_passbook"},
			AuthenticationRequirements: commonAuth,
			HumanInterventionSteps:     commonSteps,
			SubmissionVerification:     "manual_portal_receipt_entry",
			IntegrationStatus:          IntegrationStatusStage1Verified,
			LiveDOMVerified:            true,
			LastVerifiedAt:             "2026-12-07 (Live JanSamarth Agri Infrastructure Loan public eligibility form verified)",
			TermsSummary:               "JanSamarth AIF public eligibility assessment + manual OTP/KYC.",
		},
		"startup-india": {
			SchemeID:          "startup-india",
			SchemeNameEn:      "Startup / Stand-Up Business Credit Scheme",
			PortalFamily:      PortalFamilyJanSamarth,
			OfficialPortalURL: "https://www.jansamarth.in/home",
			ApplicationURL:    "https://www.jansamarth.in/home",
			IntegrationMethod: MethodBrowserAssisted,
			RequiredFields:    []string{"startup_entity_type", "incorporation_date", "is_split_reconstruction", "startup_funding_purpose", "estimated_project_cost_inr", "own_contribution_inr"},
			FieldMappings: []FieldMappingSpec{
				{InternalField: "startup_entity_type", PortalLabelHints: []string{"Type of Applicant", "Private Limited Company", "Registered Partnership", "Limited Liability Partnership"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "incorporation_date", PortalLabelHints: []string{"Enter your Date of Incorporation"}, InputType: "date", PortalStep: "eligibility_assessment"},
				{InternalField: "is_split_reconstruction", PortalLabelHints: []string{"splitting up or reconstruction"}, InputType: "radio", PortalStep: "eligibility_assessment"},
				{InternalField: "startup_funding_purpose", PortalLabelHints: []string{"Prototype", "Marketing and sales", "Licenses"}, InputType: "custom_dropdown", PortalStep: "eligibility_assessment"},
				{InternalField: "estimated_project_cost_inr", PortalLabelHints: []string{"estimated project cost", "INR"}, InputType: "currency", PortalStep: "eligibility_assessment"},
				{InternalField: "own_contribution_inr", PortalLabelHints: []string{"own source", "INR"}, InputType: "currency", PortalStep: "eligibility_assessment"},
			},
			DocumentRequirements:       []string{"pan", "bank_passbook"},
			AuthenticationRequirements: commonAuth,
			HumanInterventionSteps:     commonSteps,
			SubmissionVerification:     "manual_portal_receipt_entry",
			IntegrationStatus:          IntegrationStatusStage1Verified,
			LiveDOMVerified:            true,
			LastVerifiedAt:             "2026-12-07 (Live JanSamarth Loan for Startups eligibility flow verified)",
			TermsSummary:               "JanSamarth Startup credit assessment + manual PAN/OTP login.",
		},
	}
}
