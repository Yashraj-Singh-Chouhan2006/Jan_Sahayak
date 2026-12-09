package portal

import (
	"sort"
	"strings"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
)

const (
	MethodOfficialAPI     = "official_api"
	MethodBrowserAssisted = "browser_assisted"
	MethodGuidedHandoff   = "guided_handoff"

	IntegrationStatusVerified             = "verified"
	IntegrationStatusStage1Verified       = "stage1_dom_verified_stage2_auth_gated"
	IntegrationStatusPartialUnverifiedDOM = "partial_unverified_dom"
	IntegrationStatusGuidedOnly           = "guided_only"
)

// FieldMappingSpec defines how an internal citizen/application value maps onto an official portal control.
// Live DOM selectors must NEVER be guessed; unverified portals keep VerifiedDOMSelectors empty and rely
// strictly on accessible label hints and citizen verification in a visible browser.
type FieldMappingSpec struct {
	InternalField        string   `json:"internal_field"`
	PortalLabelHints     []string `json:"portal_label_hints"`
	VerifiedDOMSelectors []string `json:"verified_dom_selectors"`
	InputType            string   `json:"input_type"` // "text" | "select" | "radio" | "checkbox" | "number" | "human_only"
	SensitiveMask        bool     `json:"sensitive_mask,omitempty"`
	DependsOn            string   `json:"depends_on,omitempty"`
	HumanGate            string   `json:"human_gate,omitempty"` // "CAPTCHA" | "AADHAAR_OTP" | "MOBILE_OTP" | "CONSENT"
	PortalStep           string   `json:"portal_step"`
	Notes                string   `json:"notes,omitempty"`
}

// SchemePortalEntry declares how JanSahayak legally & technically integrates with an official portal.
type SchemePortalEntry struct {
	SchemeID                   string             `json:"scheme_id"`
	SchemeNameEn               string             `json:"scheme_name_en"`
	PortalFamily               string             `json:"portal_family,omitempty"`
	OfficialPortalURL          string             `json:"official_portal_url"`
	ApplicationURL             string             `json:"application_url"`
	IntegrationMethod          string             `json:"integration_method"` // official_api | browser_assisted | guided_handoff
	RequiredFields             []string           `json:"required_fields"`
	OptionalFields             []string           `json:"optional_fields"`
	FieldMappings              []FieldMappingSpec `json:"field_mappings"`
	DocumentRequirements       []string           `json:"document_requirements"`
	AuthenticationRequirements []string           `json:"authentication_requirements"`
	HumanInterventionSteps     []string           `json:"human_intervention_steps"`
	SubmissionVerification     string             `json:"submission_verification_method"`
	IntegrationStatus          string             `json:"integration_status"`
	LiveDOMVerified            bool               `json:"live_dom_verified"`
	LastVerifiedAt             string             `json:"last_verified_at"`
	TermsSummary               string             `json:"terms_summary"`
}

// Registry provides explicit per-scheme portal capabilities. Unknown schemes default strictly to guided_handoff.
type Registry struct {
	entries map[string]SchemePortalEntry
}

// NewDefaultRegistry initializes JanSahayak's verified/documented scheme portal registry.
func NewDefaultRegistry() *Registry {
	entries := map[string]SchemePortalEntry{
		"pm-kisan": {
			SchemeID:          "pm-kisan",
			SchemeNameEn:      "Pradhan Mantri Kisan Samman Nidhi (PM-KISAN)",
			OfficialPortalURL: "https://pmkisan.gov.in/",
			ApplicationURL:    "https://pmkisan.gov.in/RegistrationFormupdated.aspx",
			IntegrationMethod: MethodBrowserAssisted,
			RequiredFields: []string{
				"applicant_name",
				"father_or_spouse_name",
				"gender",
				"state_code",
				"district",
				"bank_name",
				"bank_ifsc",
				"bank_account_no",
				"khasra_number",
				"land_area_hectares",
				"family_govt_employee_or_taxpayer",
			},
			OptionalFields: []string{
				"mobile_number",
				"sub_district",
				"block",
				"village",
				"rural_urban",
				"caste_category",
				"farmer_type",
				"ownership_type",
				"agristack_farmer_id",
			},
			FieldMappings: []FieldMappingSpec{
				{
					InternalField:        "aadhaar_masked",
					PortalLabelHints:     []string{"Enter Aadhaar No", "Enter Aadhaar No :", "Aadhaar No"},
					VerifiedDOMSelectors: []string{"#txtsrch", "input[name='ctl00$ContentPlaceHolder1$txtsrch']"},
					InputType:            "human_only",
					SensitiveMask:        true,
					HumanGate:            "AADHAAR_OTP",
					PortalStep:           "step1_initial_gate",
					Notes:                "LIVE DOM VERIFIED (type=password, maxlength=12, onpaste=return false, AES encrypted via encryptBeforePostback). STRICT HUMAN-ONLY GATE.",
				},
				{
					InternalField:        "mobile_number",
					PortalLabelHints:     []string{"Enter Mobile No", "Enter Mobile No :", "Mobile No"},
					VerifiedDOMSelectors: []string{"#ContentPlaceHolder1_txtMobileNo", "input[name='ctl00$ContentPlaceHolder1$txtMobileNo']"},
					InputType:            "text",
					PortalStep:           "step1_initial_gate",
					Notes:                "LIVE DOM VERIFIED (type=text, maxlength=10, minlength=10, isNumberKey numeric filter). Requires 10-digit Indian mobile without +91.",
				},
				{
					InternalField:        "state_code",
					PortalLabelHints:     []string{"State", "--Select State--"},
					VerifiedDOMSelectors: []string{"#ContentPlaceHolder1_DropDownState", "select[name='ctl00$ContentPlaceHolder1$DropDownState']"},
					InputType:            "select",
					PortalStep:           "step1_initial_gate",
					Notes:                "LIVE DOM VERIFIED (37 State/UT uppercase options mapped to NIC integer IDs, e.g., 23=MADHYA PRADESH).",
				},
				{
					InternalField:        "captcha_code",
					PortalLabelHints:     []string{"Captcha Code", "Capcha", "Captcha"},
					VerifiedDOMSelectors: []string{"#ContentPlaceHolder1_txtcaptcha", "input[name='ctl00$ContentPlaceHolder1$txtcaptcha']"},
					InputType:            "human_only",
					HumanGate:            "CAPTCHA",
					PortalStep:           "step1_initial_gate",
					Notes:                "LIVE DOM VERIFIED (base64 Capcha image + #ContentPlaceHolder1_refreshcaptch). STRICT HUMAN-ONLY GATE; never auto-filled or submitted.",
				},
				{
					InternalField:        "portal_aadhaar_consent",
					PortalLabelHints:     []string{"I understand and agree with the above statements", "Consent"},
					VerifiedDOMSelectors: []string{"#chkDeclaration", "input[name='chkDec']"},
					InputType:            "human_only",
					HumanGate:            "CONSENT",
					PortalStep:           "step1_initial_gate",
					Notes:                "LIVE DOM VERIFIED (Aadhaar consent modal checkbox invoking confirmCheck()). STRICT HUMAN-ONLY GATE.",
				},
				{
					InternalField:        "rural_urban",
					PortalLabelHints:     []string{"Rural Farmer Registration", "Urban Farmer Registration", "Rural", "Urban"},
					VerifiedDOMSelectors: []string{},
					InputType:            "radio",
					PortalStep:           "step2_post_otp_form",
					Notes:                "Not present on initial RegistrationFormupdated.aspx Stage 1 screen; handled via accessible label match if rendered in Stage 2 post-OTP.",
				},
				{
					InternalField:        "district",
					PortalLabelHints:     []string{"District"},
					VerifiedDOMSelectors: []string{},
					InputType:            "select",
					DependsOn:            "state_code",
					PortalStep:           "step2_post_otp_form",
				},
				{
					InternalField:        "sub_district",
					PortalLabelHints:     []string{"Sub-District", "Tehsil", "Taluk"},
					VerifiedDOMSelectors: []string{},
					InputType:            "select",
					DependsOn:            "district",
					PortalStep:           "step2_post_otp_form",
				},
				{
					InternalField:        "block",
					PortalLabelHints:     []string{"Block"},
					VerifiedDOMSelectors: []string{},
					InputType:            "select",
					DependsOn:            "sub_district",
					PortalStep:           "step2_post_otp_form",
				},
				{
					InternalField:        "village",
					PortalLabelHints:     []string{"Village"},
					VerifiedDOMSelectors: []string{},
					InputType:            "select",
					DependsOn:            "block",
					PortalStep:           "step2_post_otp_form",
				},
				{
					InternalField:        "applicant_name",
					PortalLabelHints:     []string{"Applicant Name", "Farmer Name", "Name of Farmer"},
					VerifiedDOMSelectors: []string{},
					InputType:            "text",
					PortalStep:           "step2_post_otp_form",
				},
				{
					InternalField:        "dob",
					PortalLabelHints:     []string{"Date of Birth", "DOB", "Birth Date"},
					VerifiedDOMSelectors: []string{},
					InputType:            "date",
					PortalStep:           "step2_post_otp_form",
				},
				{
					InternalField:        "gender",
					PortalLabelHints:     []string{"Gender"},
					VerifiedDOMSelectors: []string{},
					InputType:            "select",
					PortalStep:           "step2_post_otp_form",
				},
				{
					InternalField:        "caste_category",
					PortalLabelHints:     []string{"Category", "Caste Category"},
					VerifiedDOMSelectors: []string{},
					InputType:            "select",
					PortalStep:           "step2_post_otp_form",
				},
				{
					InternalField:        "father_or_spouse_name",
					PortalLabelHints:     []string{"Father's / Mother's / Spouse's Name", "Father", "Husband Name", "Father/Mother/Husband Name"},
					VerifiedDOMSelectors: []string{},
					InputType:            "text",
					PortalStep:           "step2_post_otp_form",
				},
				{
					InternalField:        "bank_name",
					PortalLabelHints:     []string{"Bank Name"},
					VerifiedDOMSelectors: []string{},
					InputType:            "select",
					PortalStep:           "step2_post_otp_form",
				},
				{
					InternalField:        "bank_ifsc",
					PortalLabelHints:     []string{"IFSC", "IFSC Code"},
					VerifiedDOMSelectors: []string{},
					InputType:            "text",
					PortalStep:           "step2_post_otp_form",
				},
				{
					InternalField:        "bank_account_no",
					PortalLabelHints:     []string{"Account Number", "Account No"},
					VerifiedDOMSelectors: []string{},
					InputType:            "text",
					SensitiveMask:        true,
					PortalStep:           "step2_post_otp_form",
				},
				{
					InternalField:        "ownership_type",
					PortalLabelHints:     []string{"Land Ownership", "Single", "Joint"},
					VerifiedDOMSelectors: []string{},
					InputType:            "radio",
					PortalStep:           "step2_post_otp_form",
				},
				{
					InternalField:        "co_owner_name",
					PortalLabelHints:     []string{"Co-Owner Name(s)", "Co-Owner Name", "Joint Holder Name"},
					VerifiedDOMSelectors: []string{},
					InputType:            "text",
					DependsOn:            "ownership_type",
					PortalStep:           "step2_post_otp_form",
				},
				{
					InternalField:        "khasra_number",
					PortalLabelHints:     []string{"Survey / Khasra No.", "Survey/Khata No", "Khasra No", "Dag No"},
					VerifiedDOMSelectors: []string{},
					InputType:            "text",
					PortalStep:           "step2_post_otp_form",
				},
				{
					InternalField:        "land_area_hectares",
					PortalLabelHints:     []string{"Land Area (Hectares)", "Land Area", "Area", "Area (in Hectare)"},
					VerifiedDOMSelectors: []string{},
					InputType:            "number",
					PortalStep:           "step2_post_otp_form",
				},
				{
					InternalField:        "portal_self_declaration",
					PortalLabelHints:     []string{"Self Declaration", "I hereby declare", "Agree"},
					VerifiedDOMSelectors: []string{},
					InputType:            "human_only",
					HumanGate:            "CONSENT",
					PortalStep:           "step3_final_review",
					Notes:                "Hard stop: citizen must manually accept self-declaration consent and click final Submit.",
				},
			},
			DocumentRequirements: []string{
				"aadhaar (identity & UIDAI OTP eKYC reference)",
				"bank_passbook (NPCI DBT Aadhaar-seeded account & IFSC verification)",
				"land_record (Khatauni / Khasra / 7-12 extract uploaded if state step requests)",
			},
			AuthenticationRequirements: []string{
				"UIDAI_AADHAAR_OTP",
				"MOBILE_OTP",
				"CAPTCHA_HUMAN",
				"EXPLICIT_SELF_DECLARATION_CONSENT",
			},
			HumanInterventionSteps: []string{
				"Select Rural or Urban registration and enter Aadhaar Number + Mobile Number directly on https://pmkisan.gov.in/",
				"Solve the portal CAPTCHA and click Get OTP manually",
				"Enter Mobile OTP and Aadhaar OTP sent by UIDAI",
				"Verify dependent location dropdowns (State -> District -> Sub-District -> Block -> Village) and AgriStack Farmer ID if state requires it",
				"Attach land ownership PDF/scan if prompted on state form",
				"Review all pre-filled personal, banking, and Khasra/land area values, manually tick Self-Declaration consent, click Submit, and record the official PM-KISAN Registration/Acknowledgement Reference",
			},
			SubmissionVerification: "acknowledgement_reference_and_portal_status_lookup",
			IntegrationStatus:      IntegrationStatusStage1Verified,
			LiveDOMVerified:        true,
			LastVerifiedAt:         "2026-12-03 (Stage 1 live DOM verified via CDP on https://pmkisan.gov.in/RegistrationFormupdated.aspx; Stage 2 blocked by UIDAI Aadhaar + CAPTCHA + Get OTP gate)",
			TermsSummary:           "NIC / Dept. of Agriculture & Farmers Welfare portal: personal/Aadhaar info must be voluntarily supplied by applicant; automated CAPTCHA/OTP bypass or unauthorized credential scraping is prohibited.",
		},
		"ladli-behna": {
			SchemeID:                   "ladli-behna",
			SchemeNameEn:               "Mukhyamantri Ladli Behna Yojana",
			OfficialPortalURL:          "https://cmladlibahna.mp.gov.in/",
			ApplicationURL:             "https://cmladlibahna.mp.gov.in/",
			IntegrationMethod:          MethodGuidedHandoff,
			RequiredFields:             []string{"applicant_name", "gender", "state_code", "samagra_id", "bank_account_no", "bank_ifsc"},
			OptionalFields:             []string{"annual_income_inr", "marital_status"},
			DocumentRequirements:       []string{"aadhaar", "samagra_id", "bank_passbook"},
			AuthenticationRequirements: []string{"CAMP_OR_GRAM_PANCHAYAT_EKYC_BIOMETRIC"},
			HumanInterventionSteps: []string{
				"Use local PDF packet and visit official MP Ladli Behna portal or Gram Panchayat/Ward camp for biometric/eKYC filing",
			},
			SubmissionVerification: "manual_portal_receipt_entry",
			IntegrationStatus:      IntegrationStatusGuidedOnly,
			LiveDOMVerified:        false,
			LastVerifiedAt:         "2026-12-02",
			TermsSummary:           "Assisted through official portal handoff & offline verified PDF packet only.",
		},
		"ayushman-bharat": {
			SchemeID:                   "ayushman-bharat",
			SchemeNameEn:               "Ayushman Bharat Pradhan Mantri Jan Arogya Yojana (AB-PMJAY)",
			OfficialPortalURL:          "https://beneficiary.nha.gov.in/",
			ApplicationURL:             "https://beneficiary.nha.gov.in/",
			IntegrationMethod:          MethodGuidedHandoff,
			RequiredFields:             []string{"applicant_name", "ration_card_number", "family_member_count"},
			OptionalFields:             []string{"state_code", "district"},
			DocumentRequirements:       []string{"aadhaar", "ration_card"},
			AuthenticationRequirements: []string{"NHA_AADHAAR_OTP_OR_FACE_AUTH"},
			HumanInterventionSteps: []string{
				"Verify SECC/Ration Card family entitlement on beneficiary.nha.gov.in and complete NHA Aadhaar OTP eKYC directly",
			},
			SubmissionVerification: "manual_portal_receipt_entry",
			IntegrationStatus:      IntegrationStatusGuidedOnly,
			LiveDOMVerified:        false,
			LastVerifiedAt:         "2026-12-02",
			TermsSummary:           "No open public submission API; uses official NHA portal handoff.",
		},
		"pm-mudra": {
			SchemeID:                   "pm-mudra",
			SchemeNameEn:               "Pradhan Mantri Mudra Yojana (PMMY)",
			OfficialPortalURL:          "https://www.jansamarth.in/",
			ApplicationURL:             "https://www.jansamarth.in/",
			IntegrationMethod:          MethodGuidedHandoff,
			RequiredFields:             []string{"applicant_name", "pan_number", "business_activity", "requested_loan_amount_inr", "bank_account_no", "bank_ifsc"},
			DocumentRequirements:       []string{"aadhaar", "pan", "bank_passbook"},
			AuthenticationRequirements: []string{"JANSAMARTH_OTP_AND_KYC"},
			HumanInterventionSteps: []string{
				"Open JanSamarth portal, link verified PAN/Bank details, and apply directly with selected lending bank",
			},
			SubmissionVerification: "manual_portal_receipt_entry",
			IntegrationStatus:      IntegrationStatusGuidedOnly,
			LiveDOMVerified:        false,
			LastVerifiedAt:         "2026-12-02",
			TermsSummary:           "Guided official JanSamarth handoff + verified local PDF packet.",
		},
		"pm-awas-gramin": {
			SchemeID:                   "pm-awas-gramin",
			SchemeNameEn:               "Pradhan Mantri Awaas Yojana - Gramin (PMAY-G)",
			OfficialPortalURL:          "https://pmayg.nic.in/",
			ApplicationURL:             "https://pmayg.nic.in/",
			IntegrationMethod:          MethodGuidedHandoff,
			RequiredFields:             []string{"applicant_name", "ration_card_number", "annual_income_inr", "bank_account_no", "bank_ifsc"},
			DocumentRequirements:       []string{"aadhaar", "ration_card", "bank_passbook", "income_certificate"},
			AuthenticationRequirements: []string{"GRAM_SABHA_SECC_AND_AWAASSOFT_VERIFICATION"},
			HumanInterventionSteps: []string{
				"Take printed JanSahayak packet to Gram Panchayat Secretary / AwaasSoft verification center",
			},
			SubmissionVerification: "manual_portal_receipt_entry",
			IntegrationStatus:      IntegrationStatusGuidedOnly,
			LiveDOMVerified:        false,
			LastVerifiedAt:         "2026-12-02",
			TermsSummary:           "Village/Gram Sabha verification workflow; guided handoff only.",
		},
	}
	for k, v := range janSamarthRegistryEntries() {
		entries[k] = v
	}
	for k, v := range additionalLivePortalEntries() {
		entries[k] = v
	}
	return &Registry{entries: entries}
}

func additionalLivePortalEntries() map[string]SchemePortalEntry {
	return map[string]SchemePortalEntry{
		"e-shram": {
			SchemeID:                   "e-shram",
			SchemeNameEn:               "e-Shram Unorganised Worker Registration (NDUW)",
			PortalFamily:               "universal",
			OfficialPortalURL:          "https://register.eshram.gov.in/#/user/self",
			ApplicationURL:             "https://register.eshram.gov.in/#/user/self",
			IntegrationMethod:          MethodBrowserAssisted,
			RequiredFields:             []string{"mobile_number", "epfo_member", "esic_member"},
			FieldMappings:              []FieldMappingSpec{},
			DocumentRequirements:       []string{"aadhaar", "bank_passbook"},
			AuthenticationRequirements: []string{"CAPTCHA_HUMAN", "AADHAAR_LINKED_MOBILE_OTP", "AADHAAR_EKYC"},
			HumanInterventionSteps:     []string{"Auto-fills mobile number + EPFO/ESIC status, then stops safely at Captcha & OTP."},
			SubmissionVerification:     "manual_portal_receipt_entry",
			IntegrationStatus:          IntegrationStatusStage1Verified,
			LiveDOMVerified:            true,
			LastVerifiedAt:             "2026-12-08 (Live register.eshram.gov.in/#/user/self DOM verified)",
			TermsSummary:               "Live e-Shram worker registration form + manual Captcha/OTP verification.",
		},
		"nfsa": {
			SchemeID:                   "nfsa",
			SchemeNameEn:               "NFSA Ration Card & Citizen Corner (One Nation One Ration Card)",
			PortalFamily:               "universal",
			OfficialPortalURL:          "https://nfsa.gov.in/portal/apply_ration_card",
			ApplicationURL:             "https://nfsa.gov.in/Public/frmPublicGetMyRCDetails.aspx",
			IntegrationMethod:          MethodBrowserAssisted,
			RequiredFields:             []string{"ration_card_number", "state_code"},
			FieldMappings:              []FieldMappingSpec{},
			DocumentRequirements:       []string{"aadhaar", "ration_card"},
			AuthenticationRequirements: []string{"CAPTCHA_HUMAN", "RATION_OR_AADHAAR_OTP"},
			HumanInterventionSteps:     []string{"Auto-discovers working NFSA URLs if broken links exist, pre-fills Ration Card details, and stops safely at Captcha/OTP."},
			SubmissionVerification:     "manual_portal_receipt_entry",
			IntegrationStatus:          IntegrationStatusStage1Verified,
			LiveDOMVerified:            true,
			LastVerifiedAt:             "2026-12-08 (Live nfsa.gov.in RC Details & CRF Public Login DOM verified)",
			TermsSummary:               "Live NFSA Ration Card status / registration workflow with manual Captcha & OTP.",
		},
		"pmv": {
			SchemeID:                   "pmv",
			SchemeNameEn:               "PM Vishwakarma Artisan Scheme",
			PortalFamily:               "universal",
			OfficialPortalURL:          "https://pmvishwakarma.gov.in/",
			ApplicationURL:             "https://pmvishwakarma.gov.in/Login",
			IntegrationMethod:          MethodBrowserAssisted,
			RequiredFields:             []string{"mobile_number", "trade_category"},
			FieldMappings:              []FieldMappingSpec{},
			DocumentRequirements:       []string{"aadhaar", "bank_passbook"},
			AuthenticationRequirements: []string{"CAPTCHA_HUMAN", "MOBILE_OTP", "AADHAAR_BIOMETRIC_OR_EKYC"},
			HumanInterventionSteps:     []string{"Navigates to Applicant Login, pre-fills mobile number, and pauses safely at Captcha & OTP."},
			SubmissionVerification:     "manual_portal_receipt_entry",
			IntegrationStatus:          IntegrationStatusStage1Verified,
			LiveDOMVerified:            true,
			LastVerifiedAt:             "2026-12-08 (Live pmvishwakarma.gov.in/Login #MobileNo + #CaptchaValue DOM verified)",
			TermsSummary:               "Live PM Vishwakarma portal login/application handoff with manual Captcha & OTP.",
		},
		"nsp": {
			SchemeID:                   "nsp",
			SchemeNameEn:               "National Scholarship Portal (NSP OTR & Application)",
			PortalFamily:               "universal",
			OfficialPortalURL:          "https://scholarships.gov.in/",
			ApplicationURL:             "https://scholarships.gov.in/otrapplication/#/login-page",
			IntegrationMethod:          MethodBrowserAssisted,
			RequiredFields:             []string{"otr_id", "applicant_name"},
			FieldMappings:              []FieldMappingSpec{},
			DocumentRequirements:       []string{"aadhaar", "income_certificate", "bank_passbook"},
			AuthenticationRequirements: []string{"AADHAAR_OTR_CONSENT", "CAPTCHA_HUMAN", "MOBILE_OTP"},
			HumanInterventionSteps:     []string{"Navigates to NSP OTR / Login portal and stops safely at Aadhaar consent checkboxes & Captcha."},
			SubmissionVerification:     "manual_portal_receipt_entry",
			IntegrationStatus:          IntegrationStatusStage1Verified,
			LiveDOMVerified:            true,
			LastVerifiedAt:             "2026-12-08 (Live scholarships.gov.in/otrapplication/ DOM verified)",
			TermsSummary:               "Live NSP scholarship portal workflow with manual consent & Captcha.",
		},
	}
}

// Get resolves an explicit portal entry or synthesizes an honest guided_handoff entry for any scheme.
func (r *Registry) Get(scheme *models.Scheme, slug string) SchemePortalEntry {
	key := strings.ToLower(strings.TrimSpace(slug))
	if canonical, ok := janSamarthAliasMap[key]; ok {
		key = canonical
	} else if strings.Contains(key, "eshram") || strings.Contains(key, "e-shram") {
		key = "e-shram"
	} else if key == "ration-card" || key == "onorc" || key == "one-nation-one-ration-card" || strings.Contains(key, "ration-card") {
		key = "nfsa"
	} else if key == "pm-vishwakarma" || key == "vishwakarma" {
		key = "pmv"
	} else if key == "national-scholarship" || key == "national-scholarship-portal" || key == "csspostmsossi" {
		key = "nsp"
	}
	if entry, ok := r.entries[key]; ok {
		return cloneEntry(entry)
	}

	portalURL := "https://www.myscheme.gov.in/"
	appURL := "https://www.myscheme.gov.in/"
	nameEn := key
	if scheme != nil {
		if scheme.NameEn != "" {
			nameEn = scheme.NameEn
		}
		if scheme.SourceURL != "" {
			portalURL = scheme.SourceURL
			appURL = scheme.SourceURL
		} else if scheme.Slug != "" {
			portalURL = "https://www.myscheme.gov.in/schemes/" + scheme.Slug
			appURL = portalURL
		}
	}
	return SchemePortalEntry{
		SchemeID:                   key,
		SchemeNameEn:               nameEn,
		OfficialPortalURL:          portalURL,
		ApplicationURL:             appURL,
		IntegrationMethod:          MethodGuidedHandoff,
		RequiredFields:             []string{"applicant_name", "state_code"},
		DocumentRequirements:       safeSchemeDocs(scheme),
		AuthenticationRequirements: []string{"OFFICIAL_PORTAL_DIRECT_AUTH"},
		HumanInterventionSteps: []string{
			"Review verified form values in JanSahayak, download the printable packet, and apply directly on the official portal URL.",
		},
		SubmissionVerification: "manual_portal_receipt_entry",
		IntegrationStatus:      IntegrationStatusGuidedOnly,
		LiveDOMVerified:        false,
		LastVerifiedAt:         "2026-12-02",
		TermsSummary:           "Only guided handoff is supported; JanSahayak never auto-submits schemes without verified integration.",
	}
}

// List returns all explicitly configured registry entries sorted by scheme_id.
func (r *Registry) List() []SchemePortalEntry {
	out := make([]SchemePortalEntry, 0, len(r.entries))
	for _, v := range r.entries {
		out = append(out, cloneEntry(v))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SchemeID < out[j].SchemeID })
	return out
}

func safeSchemeDocs(sc *models.Scheme) []string {
	if sc == nil || len(sc.RequiredDocs) == 0 {
		return []string{"aadhaar", "bank_passbook"}
	}
	out := make([]string, len(sc.RequiredDocs))
	copy(out, sc.RequiredDocs)
	return out
}

func cloneEntry(in SchemePortalEntry) SchemePortalEntry {
	out := in
	out.RequiredFields = append([]string(nil), in.RequiredFields...)
	out.OptionalFields = append([]string(nil), in.OptionalFields...)
	out.FieldMappings = append([]FieldMappingSpec(nil), in.FieldMappings...)
	out.DocumentRequirements = append([]string(nil), in.DocumentRequirements...)
	out.AuthenticationRequirements = append([]string(nil), in.AuthenticationRequirements...)
	out.HumanInterventionSteps = append([]string(nil), in.HumanInterventionSteps...)
	return out
}
