package portal

import (
	"context"
	"testing"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
)

func TestJanSamarthRegistryAliasesAndMultiSchemeSupport(t *testing.T) {
	reg := NewDefaultRegistry()

	cases := []struct {
		querySlug  string
		wantScheme string
	}{
		{"pm-mudra", "pm-mudra"},
		{"pmmy", "pm-mudra"},
		{"pm-svanidhi", "pm-svanidhi"},
		{"svanidhi", "pm-svanidhi"},
		{"pmegp", "pmegp"},
		{"kcc", "kcc"},
		{"kisan-credit-card", "kcc"},
		{"aif", "aif"},
		{"startup-india", "startup-india"},
	}
	for _, tc := range cases {
		entry := reg.Get(nil, tc.querySlug)
		if entry.SchemeID != tc.wantScheme {
			t.Fatalf("alias %q resolved to %q, want %q", tc.querySlug, entry.SchemeID, tc.wantScheme)
		}
		if entry.PortalFamily != PortalFamilyJanSamarth {
			t.Fatalf("scheme %q portal_family=%q, want %q", tc.wantScheme, entry.PortalFamily, PortalFamilyJanSamarth)
		}
		if entry.IntegrationMethod != MethodBrowserAssisted {
			t.Fatalf("scheme %q integration_method=%q, want %q", tc.wantScheme, entry.IntegrationMethod, MethodBrowserAssisted)
		}
	}
}

func TestJanSamarthAdapterWithholdsUnverifiedOCRAndPII(t *testing.T) {
	reg := NewDefaultRegistry()
	entry := reg.Get(nil, "pm-mudra")
	adapter := ResolveAdapter(entry)

	cit := &models.Citizen{
		ID:           "cit-js-test",
		FullName:     "Asha Devi",
		Phone:        "+91 9826012345",
		StateCode:    "MP",
		District:     "Sehore",
		ConsentGiven: true,
		ProfileData: map[string]any{
			"gender":                     "Female",
			"caste_category":             "OBC",
			"urban_rural":                "Rural",
			"business_activity_status":   "New",
			"business_nature":            "Trading",
			"applicant_constitution":     "Individual",
			"estimated_project_cost_inr": "150000",
			"own_contribution_inr":       "15000",
		},
	}

	app := &models.Application{
		ID:         "app-js-test",
		CitizenID:  cit.ID,
		SchemeSlug: "pm-mudra",
		FormData: map[string]any{
			"business_nature":            "Trading",
			"estimated_project_cost_inr": "150000",
			// Unverified OCR value from uploaded invoice/document:
			"own_contribution_inr": "20000",
		},
		FieldProvenance: map[string]models.ProvenanceEntry{
			"business_nature": {
				Source:     "user_profile.business_nature",
				Confidence: 0.96,
				Verified:   true,
			},
			"estimated_project_cost_inr": {
				Source:     "user_input.project_cost",
				Confidence: 0.95,
				Verified:   true,
			},
			"own_contribution_inr": {
				Source:     "vault:bank_passbook",
				Confidence: 0.72,
				Verified:   false, // MUST NOT auto-fill unverified OCR automatically!
			},
		},
	}

	plan, err := adapter.PreparePortalSession(context.Background(), cit, app, entry, PreparePortalSessionRequest{
		PortalConsent: true,
	})
	if err != nil {
		t.Fatalf("PreparePortalSession failed: %v", err)
	}
	if plan.PortalFamily != PortalFamilyJanSamarth {
		t.Fatalf("expected portal_family=%s, got %s", PortalFamilyJanSamarth, plan.PortalFamily)
	}

	var foundOwnContrib *MappedPortalField
	var foundCaptcha *MappedPortalField
	var foundBizNature *MappedPortalField
	for i := range plan.PopulatedFields {
		pf := &plan.PopulatedFields[i]
		switch pf.InternalField {
		case "own_contribution_inr":
			foundOwnContrib = pf
		case "portal_login_captcha":
			foundCaptcha = pf
		case "business_nature":
			foundBizNature = pf
		}
	}

	if foundOwnContrib == nil || foundOwnContrib.Value != nil || foundOwnContrib.SourceType != "unverified_ocr" || foundOwnContrib.Verified {
		t.Fatalf("unverified OCR field must have Value=nil and SourceType=unverified_ocr, got %+v", foundOwnContrib)
	}
	if foundCaptcha == nil || foundCaptcha.Value != nil || foundCaptcha.HumanGate != "CAPTCHA" {
		t.Fatalf("CAPTCHA gate must never be pre-filled, got %+v", foundCaptcha)
	}
	if foundBizNature == nil || foundBizNature.Value != "Trading" || !foundBizNature.Verified {
		t.Fatalf("verified field business_nature must populate cleanly, got %+v", foundBizNature)
	}
}
