package gemini

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestDemoFallbackOCR_NeverInjectsPlaceholderPersonas(t *testing.T) {
	ai := NewDemoFallbackClient(1536)

	// Valid PNG bytes with zero extractable text must NOT populate synthetic "Ramesh Patel" fields.
	minimalPNG := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53,
		0xde, 0x00, 0x00, 0x00, 0x0c, 0x49, 0x44, 0x41,
		0x54, 0x08, 0xd7, 0x63, 0xf8, 0xcf, 0xc0, 0x00,
		0x00, 0x03, 0x01, 0x01, 0x00, 0x18, 0xdd, 0x8d,
		0xb0, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e,
		0x44, 0xae, 0x42, 0x60, 0x82,
	}

	res, err := ai.ExtractDocumentOCR(context.Background(), "citizen_aadhaar.png", "image/png", minimalPNG, "aadhaar")
	if err != nil {
		t.Fatalf("ExtractDocumentOCR error: %v", err)
	}
	if len(res.ExtractedFields) != 0 {
		t.Fatalf("expected 0 extracted fields on unparsed binary PNG, got placeholder/extra fields: %+v", res.ExtractedFields)
	}
	if res.ImageQuality != "unreadable" {
		t.Fatalf("expected unreadable image_quality when zero text extracted, got %q", res.ImageQuality)
	}
}

func TestSanitizeGeminiErr_RedactsAPIKeys(t *testing.T) {
	rawErr := errors.New(`Post "https://generativelanguage.googleapis.com/v1beta/models/gemini-2.5-flash:generateContent?key=AIzaSyDummySecretKey1234567890abcd": 403 Forbidden (key AIzaSyAnotherLeak9999999999999)`)
	clean := sanitizeGeminiErr(rawErr).Error()
	if strings.Contains(clean, "AIzaSy") || strings.Contains(clean, "DummySecretKey") || strings.Contains(clean, "AnotherLeak") {
		t.Fatalf("API key leaked after sanitization: %s", clean)
	}
	if !strings.Contains(clean, "[REDACTED]") {
		t.Fatalf("expected redaction marker in sanitized error: %s", clean)
	}
}

func TestPortalMonitor_MySchemeSearchAndSemanticAgeYesNo(t *testing.T) {
	ai := NewDemoFallbackClient(1536)

	// 1. MyScheme homepage (0 controls) must trigger SEARCH, never "review submitted form".
	decHome, err := ai.MonitorPortalStep(context.Background(), PortalMonitorInput{
		SchemeSlug: "pm-yasasvipmsobcebcdnts",
		SchemeName: "PM-YASASVI: Post-Matric Scholarship for OBC, EBC and DNT Students",
		CurrentURL: "https://www.myscheme.gov.in/",
		PageTitle:  "myScheme",
		PageKind:   "homepage",
		SearchBoxes: []PortalMonitorSearchBox{
			{Index: 0, Tag: "button", Label: "Enter scheme name to search...", Placeholder: "Enter scheme name to search...", IsTrigger: true},
		},
		Clickables: []PortalMonitorClickable{
			{Index: 0, Tag: "button", Text: "Sign In"},
			{Index: 1, Tag: "button", Text: "Find Schemes For You"},
		},
	})
	if err != nil {
		t.Fatalf("MonitorPortalStep homepage error: %v", err)
	}
	if decHome.Mode != "SEARCH" || decHome.SearchIndex != 0 || decHome.SearchQuery == "" {
		t.Fatalf("expected SEARCH on MyScheme homepage with SearchIndex=0, got %+v", decHome)
	}
	if strings.Contains(strings.ToLower(decHome.UserMessage), "submitted form") {
		t.Fatalf("hallucinated submitted form message on empty homepage: %q", decHome.UserMessage)
	}

	// 2. Unseen form with Age <select 1..115>, Gender radio, Student Yes/No, Differently Abled Yes/No, and CAPTCHA human gate.
	decForm, err := ai.MonitorPortalStep(context.Background(), PortalMonitorInput{
		SchemeSlug: "pm-yasasvipmsobcebcdnts",
		SchemeName: "PM-YASASVI Post-Matric Scholarship",
		CurrentURL: "https://www.myscheme.gov.in/find-scheme",
		PageTitle:  "Find Schemes",
		CitizenProfile: map[string]any{
			"age":                 25,
			"gender":              "Female",
			"is_student":          true,
			"is_differently_abled": false,
			"caste_category":      "OBC",
		},
		Controls: []PortalMonitorControl{
			{Index: 0, Tag: "select", ControlKind: "native_select", Type: "select", Label: "*and your age is years", Options: []string{"1", "20", "25", "50", "80"}, Required: true},
			{Index: 1, Tag: "button", ControlKind: "button_option_group", Type: "radio", Label: "Are you a student?", Options: []string{"Yes", "No"}, Required: true},
			{Index: 2, Tag: "input", ControlKind: "native_radio_group", Type: "radio", Label: "Are you differently abled?", Options: []string{"Yes", "No"}, Required: true},
			{Index: 3, Tag: "input", ControlKind: "native_radio_group", Type: "radio", Label: "*You belong to...", Options: []string{"General", "Other Backward Class (OBC)", "Scheduled Caste (SC)"}, Required: true},
			{Index: 4, Tag: "input", ControlKind: "text_input", Type: "text", Label: "Enter Security Captcha", IsHumanGate: true, HumanGateType: "CAPTCHA"},
		},
		Clickables: []PortalMonitorClickable{
			{Index: 0, Tag: "button", Text: "Next"},
		},
	})
	if err != nil {
		t.Fatalf("MonitorPortalStep form error: %v", err)
	}
	if decForm.Mode != "FILL" {
		t.Fatalf("expected FILL mode, got %+v", decForm)
	}
	fillMap := map[int]any{}
	for _, f := range decForm.Fills {
		fillMap[f.ControlIndex] = f.Value
	}
	if fillMap[0] != "25" || fillMap[1] != "Yes" || fillMap[2] != "No" || fillMap[3] != "Other Backward Class (OBC)" {
		t.Fatalf("unexpected semantic fills: %+v", fillMap)
	}
	if _, leaked := fillMap[4]; leaked {
		t.Fatalf("CAPTCHA gate control index 4 must NEVER be filled")
	}
	if decForm.NextStepIndex != -1 || !decForm.ShouldPauseForHuman {
		t.Fatalf("must NOT auto-advance Next and must pause when CAPTCHA gate is present: %+v", decForm)
	}

	// 3. Completely unseen Judge form labels ("Beneficiary Legal Name", "Years Elapsed Since Birth", "Family Yearly Gross Earnings", "formal education").
	decJudge, err := ai.MonitorPortalStep(context.Background(), PortalMonitorInput{
		SchemeSlug: "novel-judge-scheme",
		SchemeName: "Novel State Scholarship",
		CurrentURL: "https://judge.example.gov.in/form",
		CitizenProfile: map[string]any{
			"full_name":         "Aarav Sharma",
			"age":               23,
			"annual_income_inr": "180000",
			"is_student":        true,
		},
		Controls: []PortalMonitorControl{
			{Index: 0, Tag: "input", Type: "text", Label: "Beneficiary Legal Name *", Required: true},
			{Index: 1, Tag: "input", Type: "number", Label: "Years Elapsed Since Birth *", Required: true},
			{Index: 2, Tag: "input", Type: "number", Label: "Family Yearly Gross Earnings (INR) *", Required: true},
			{Index: 3, Tag: "button", ControlKind: "button_option_group", Type: "radio", Label: "Are you currently enrolled in formal education? *", Options: []string{"Yes", "No"}, Required: true},
		},
	})
	if err != nil {
		t.Fatalf("MonitorPortalStep judge error: %v", err)
	}
	jMap := map[int]any{}
	for _, f := range decJudge.Fills {
		jMap[f.ControlIndex] = f.Value
	}
	if jMap[0] != "Aarav Sharma" || jMap[1] != "23" || jMap[2] != "180000" || jMap[3] != "Yes" {
		t.Fatalf("expected novel judge labels to map cleanly in heuristic monitor too, got: %+v", jMap)
	}
}

func TestSanitizeMonitorDecision_BlocksHallucinatedGateFillsAndUnsafeNext(t *testing.T) {
	input := PortalMonitorInput{
		Controls: []PortalMonitorControl{
			{Index: 0, Tag: "input", Type: "text", Label: "Applicant Age"},
			{Index: 1, Tag: "input", Type: "text", Label: "Aadhaar Number", IsHumanGate: true, HumanGateType: "AADHAAR_NUMBER"},
			{Index: 2, Tag: "input", Type: "text", Label: "Enter OTP", IsHumanGate: true, HumanGateType: "OTP"},
		},
		Clickables: []PortalMonitorClickable{
			{Index: 0, Tag: "button", Text: "Next"},
			{Index: 1, Tag: "button", Text: "Final Submit"},
		},
	}
	dec := PortalMonitorDecision{
		Mode: "FILL",
		Fills: []PortalMonitorFill{
			{ControlIndex: 0, CanonicalKey: "age", Value: "25", Confidence: 0.9},
			{ControlIndex: 1, CanonicalKey: "aadhaar", Value: "123456789012", Confidence: 0.9},
			{ControlIndex: 2, CanonicalKey: "otp", Value: "998877", Confidence: 0.9},
		},
		NextStepIndex: 0,
	}
	sanitizeMonitorDecision(&dec, input)
	if len(dec.Fills) != 1 || dec.Fills[0].ControlIndex != 0 {
		t.Fatalf("expected only safe control 0 fill, got %+v", dec.Fills)
	}
	if dec.NextStepIndex != -1 {
		t.Fatalf("expected NextStepIndex=-1 while unfilled human gates remain, got %d", dec.NextStepIndex)
	}
}
