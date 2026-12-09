package portal_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/portal"
)

func TestPortalRegistryCapabilitiesAreHonestAndExplicit(t *testing.T) {
	reg := portal.NewDefaultRegistry()

	pmk := reg.Get(nil, "pm-kisan")
	if pmk.IntegrationMethod != portal.MethodBrowserAssisted {
		t.Fatalf("expected pm-kisan browser_assisted, got %q", pmk.IntegrationMethod)
	}
	if !pmk.LiveDOMVerified {
		t.Fatalf("expected pm-kisan Stage 1 live DOM to be marked verified after CDP inspection of RegistrationFormupdated.aspx")
	}
	if pmk.IntegrationStatus != portal.IntegrationStatusStage1Verified {
		t.Fatalf("expected honest integration_status stage1_dom_verified_stage2_auth_gated, got %q", pmk.IntegrationStatus)
	}
	for _, fm := range pmk.FieldMappings {
		if fm.PortalStep == "step1_initial_gate" && len(fm.VerifiedDOMSelectors) == 0 {
			t.Fatalf("Stage 1 control %s should carry verified DOM selector from live page", fm.InternalField)
		}
		if fm.PortalStep != "step1_initial_gate" && len(fm.VerifiedDOMSelectors) != 0 {
			t.Fatalf("Stage 2+ control %s must keep verified_dom_selectors empty while auth-gated, found %v", fm.InternalField, fm.VerifiedDOMSelectors)
		}
	}

	// Unknown / remaining schemes must default strictly to guided_handoff (never claim auto-submit!).
	other := reg.Get(&models.Scheme{Slug: "25-ciss", NameEn: "CISS Scheme", SourceURL: "https://myscheme.gov.in/schemes/25-ciss"}, "25-ciss")
	if other.IntegrationMethod != portal.MethodGuidedHandoff {
		t.Fatalf("expected 25-ciss guided_handoff, got %q", other.IntegrationMethod)
	}
}

func TestPortalStateMachineAndEvidenceAntiSpoofing(t *testing.T) {
	// Illegal shortcut: DRAFT -> SUBMITTED must fail.
	if err := portal.CanTransition(portal.StateDraft, portal.StateSubmitted); !errors.Is(err, portal.ErrInvalidTransition) {
		t.Fatalf("expected ErrInvalidTransition for DRAFT->SUBMITTED, got %v", err)
	}
	// Legal path + failure recovery
	for _, pair := range [][2]string{
		{portal.StateDraft, portal.StateReadyToApply},
		{portal.StateReadyToApply, portal.StatePortalOpened},
		{portal.StatePortalOpened, portal.StateAwaitingUserAction},
		{portal.StateAwaitingUserAction, portal.StateReadyForFinalReview},
		{portal.StateReadyForFinalReview, portal.StateSubmitted},
		{portal.StatePortalOpened, portal.StateFailed},
		{portal.StateFailed, portal.StateReadyToApply},
	} {
		if err := portal.CanTransition(pair[0], pair[1]); err != nil {
			t.Fatalf("expected legal transition %s->%s, got %v", pair[0], pair[1], err)
		}
	}

	reg := portal.NewDefaultRegistry()
	pmk := reg.Get(nil, "pm-kisan")
	adapter := portal.ResolveAdapter(pmk)

	// Reject forged JS- local tracking ref, missing final approval, or local verification source!
	badCases := []portal.ConfirmSubmissionRequest{
		{FinalReviewApproved: false, ExternalRef: "PMK-123456", PortalName: "PM-KISAN", PortalURL: "https://pmkisan.gov.in/", AcknowledgementText: "Saved", StatusVerificationSource: "official_portal_acknowledgement"},
		{FinalReviewApproved: true, ExternalRef: "JS-PMKISAN-2026-ABCDEF", PortalName: "PM-KISAN", PortalURL: "https://pmkisan.gov.in/", AcknowledgementText: "Saved", StatusVerificationSource: "official_portal_acknowledgement"},
		{FinalReviewApproved: true, ExternalRef: "MOCK-998877", PortalName: "PM-KISAN", PortalURL: "https://pmkisan.gov.in/", AcknowledgementText: "Saved", StatusVerificationSource: "official_portal_acknowledgement"},
		{FinalReviewApproved: true, ExternalRef: "SIMULATED-REF-2026-123456", PortalName: "PM-KISAN", PortalURL: "https://pmkisan.gov.in/", AcknowledgementText: "Saved", StatusVerificationSource: "official_portal_acknowledgement"},
		{FinalReviewApproved: true, ExternalRef: "PMK-2026-998877", PortalName: "PM-KISAN", PortalURL: "https://pmkisan.gov.in/", AcknowledgementText: "Saved", StatusVerificationSource: "local_packet_prepared"},
	}
	for i, tc := range badCases {
		if err := adapter.VerifySubmissionEvidence(pmk, tc); !errors.Is(err, portal.ErrOfficialEvidenceReq) {
			t.Fatalf("bad case #%d expected ErrOfficialEvidenceReq, got %v", i, err)
		}
	}

	good := portal.ConfirmSubmissionRequest{
		FinalReviewApproved:      true,
		ExternalRef:              "UP261202998877",
		PortalName:               "PM-KISAN",
		PortalURL:                "https://pmkisan.gov.in/",
		AcknowledgementText:      "Farmer Registration Number UP261202998877 generated successfully",
		StatusVerificationSource: "official_portal_acknowledgement",
	}
	if err := adapter.VerifySubmissionEvidence(pmk, good); err != nil {
		t.Fatalf("valid official confirmation rejected: %v", err)
	}
}

func TestPMKisanAdapterValidationDependenciesAndPIIMinimization(t *testing.T) {
	reg := portal.NewDefaultRegistry()
	pmk := reg.Get(nil, "pm-kisan")
	adapter := portal.ResolveAdapter(pmk)

	citizen := &models.Citizen{ID: "c1", FullName: "Ramesh Patel", ConsentGiven: false}
	appBad := &models.Application{
		ID: "app1",
		FormData: map[string]any{
			"applicant_name":                   "Ramesh Patel",
			"bank_ifsc":                        "BADIFSC",
			"land_area_hectares":               -2.0,
			"block":                            "Ichhawar", // sub_district missing -> dependency warning
			"family_govt_employee_or_taxpayer": true,       // exclusion blocker
			"aadhaar_masked":                   "1234 5678 9012",
		},
	}

	// Requires explicit portal consent first.
	if _, err := adapter.PreparePortalSession(context.Background(), citizen, appBad, pmk, portal.PreparePortalSessionRequest{PortalConsent: false}); !errors.Is(err, portal.ErrPortalConsentReq) {
		t.Fatalf("expected ErrPortalConsentReq when portal_consent=false, got %v", err)
	}

	rep := adapter.ValidateForPortal(citizen, appBad, pmk)
	if rep.Ready || len(rep.MissingFields) == 0 || len(rep.InvalidFields) < 2 || len(rep.DependencyWarnings) == 0 || len(rep.HighRiskBlockers) < 2 {
		t.Fatalf("expected missing, invalid, dependency, and exclusion blockers; got %+v", rep)
	}

	// Clean valid profile -> human-only fields NEVER carry Aadhaar or OTP; values stay masked.
	citizen.ConsentGiven = true
	citizen.Phone = "+919826012345"
	appGood := &models.Application{
		ID: "app2",
		FormData: map[string]any{
			"applicant_name":                   "Ramesh Patel",
			"father_or_spouse_name":            "Hariram Patel",
			"gender":                           "Male",
			"state_code":                       "MP",
			"district":                         "Sehore",
			"bank_name":                        "State Bank of India",
			"bank_ifsc":                        "SBIN0004321",
			"bank_account_no":                  "900011223344",
			"khasra_number":                    "142/2",
			"land_area_hectares":               1.4,
			"family_govt_employee_or_taxpayer": false,
			"aadhaar_masked":                   "1234 5678 9012",
		},
	}

	plan, err := adapter.PreparePortalSession(context.Background(), citizen, appGood, pmk, portal.PreparePortalSessionRequest{
		PortalConsent: true,
		RuralUrban:    "Rural",
	})
	if err != nil {
		t.Fatalf("expected valid PreparePortalSession, got %v", err)
	}
	if !plan.FinalReviewRequired || !plan.Validation.Ready {
		t.Fatalf("expected ready & FinalReviewRequired=true, got %+v", plan)
	}
	var gotMob, gotState, gotDOB, gotAcct any
	for _, f := range plan.PopulatedFields {
		if f.InternalField == "mobile_number" {
			gotMob = f.Value
		}
		if f.InternalField == "state_code" {
			gotState = f.Value
		}
		if f.InternalField == "dob" {
			gotDOB = f.Value
		}
		if f.InternalField == "bank_account_no" {
			gotAcct = f.Value
		}
		if f.InternalField == "aadhaar_masked" || f.InternalField == "captcha_code" || f.InternalField == "portal_aadhaar_consent" || f.InternalField == "portal_self_declaration" {
			if f.Value != nil {
				t.Fatalf("human_only field %s must NEVER be auto-populated with PII value (%v)", f.InternalField, f.Value)
			}
		}
		if s, ok := f.Value.(string); ok && strings.Contains(s, "1234 5678 9012") {
			t.Fatalf("unmasked Aadhaar leaked in plan field %s: %q", f.InternalField, s)
		}
	}
	if gotMob != "9826012345" {
		t.Fatalf("expected normalized 10-digit mobile 9826012345, got %v", gotMob)
	}
	if gotState != "MADHYA PRADESH" {
		t.Fatalf("expected PM-KISAN option MADHYA PRADESH for state MP, got %v", gotState)
	}
	if gotAcct != "900011223344" {
		t.Fatalf("expected 12-digit bank_account_no 900011223344 preserved (not masked as Aadhaar), got %v", gotAcct)
	}
	_ = gotDOB

	// OfficialAPIAdapter must refuse unconfigured API execution honestly.
	apiAdapter := &portal.OfficialAPIAdapter{}
	if _, err := apiAdapter.PreparePortalSession(context.Background(), citizen, appGood, pmk, portal.PreparePortalSessionRequest{PortalConsent: true}); !errors.Is(err, portal.ErrOfficialAPINotAvail) {
		t.Fatalf("expected ErrOfficialAPINotAvail, got %v", err)
	}
}

func TestBuildSafeCitizenProfile_DerivedFactsAndUnverifiedExclusion(t *testing.T) {
	citizen := &models.Citizen{
		ID:        "c-student",
		FullName:  "Priya Sharma",
		Phone:     "+919981234567",
		StateCode: "MP",
		District:  "Indore",
		ProfileData: map[string]any{
			"dob":                 "2001-11-22",
			"gender":              "Female",
			"occupation":          "Startup Founder & Postgraduate Student",
			"ex_serviceman_or_ph": false,
			"annual_income_inr":   180000,
			"ration_card_number":  "MP-IND-991042",
			"unverified_field":    "SHOULD_NOT_APPEAR",
		},
		ProfileProvenance: map[string]models.ProvenanceEntry{
			"dob":              {Source: "vault:aadhaar", Verified: true, Confidence: 0.99},
			"unverified_field": {Source: "vault:unverified_ocr", Verified: false, Confidence: 0.8},
		},
	}

	safe := portal.BuildSafeCitizenProfile(citizen, nil)
	if _, leaked := safe["unverified_field"]; leaked {
		t.Fatalf("unverified OCR field leaked into BuildSafeCitizenProfile")
	}
	if age, ok := safe["age"].(int); !ok || age < 20 || age > 35 {
		t.Fatalf("expected realistic computed age from dob 2001-11-22, got %v", safe["age"])
	}
	if safe["state_name"] != "Madhya Pradesh" || safe["state_abbr"] != "MP" {
		t.Fatalf("expected state_name='Madhya Pradesh' and state_abbr='MP', got name=%v abbr=%v", safe["state_name"], safe["state_abbr"])
	}
	if safe["is_student"] != true || safe["is_differently_abled"] != false || safe["has_ration_card"] != true || safe["is_low_income"] != true {
		t.Fatalf("unexpected derived booleans: %+v", safe)
	}
}
