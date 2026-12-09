package gemini

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"bytes"
	"io"

	"google.golang.org/genai"
)

// PortalMonitorClient abstracts multimodal/LLM supervision over live Playwright browser steps.
type PortalMonitorClient interface {
	MonitorPortalStep(ctx context.Context, input PortalMonitorInput) (*PortalMonitorDecision, error)
}

// PortalMonitorControl describes one detected interactive DOM control sent to the AI supervisor.
type PortalMonitorControl struct {
	Index         int      `json:"index"`
	Tag           string   `json:"tag"`
	ControlKind   string   `json:"control_kind"`
	Type          string   `json:"type"`
	Category      string   `json:"category,omitempty"`
	Label         string   `json:"label"`
	Description   string   `json:"description,omitempty"`
	Placeholder   string   `json:"placeholder,omitempty"`
	Name          string   `json:"name,omitempty"`
	ID            string   `json:"id,omitempty"`
	CurrentValue  string   `json:"current_value"`
	Options       []string `json:"options,omitempty"`
	Required      bool     `json:"required"`
	IsHumanGate   bool     `json:"is_human_gate"`
	HumanGateType string   `json:"human_gate_type,omitempty"`
	CanonicalHint string   `json:"canonical_hint,omitempty"`
	UserEdited    bool     `json:"user_edited,omitempty"`
}

// PortalMonitorSearchBox describes a visible search box or search trigger on the current portal page.
type PortalMonitorSearchBox struct {
	Index       int    `json:"index"`
	Tag         string `json:"tag"`
	Placeholder string `json:"placeholder,omitempty"`
	Label       string `json:"label,omitempty"`
	Name        string `json:"name,omitempty"`
	ID          string `json:"id,omitempty"`
	IsTrigger   bool   `json:"is_trigger,omitempty"`
}

// PortalMonitorClickable describes a visible link/button available for navigation or wizard progression.
type PortalMonitorClickable struct {
	Index int    `json:"index"`
	Tag   string `json:"tag"`
	Role  string `json:"role,omitempty"`
	Text  string `json:"text"`
	Href  string `json:"href,omitempty"`
	ID    string `json:"id,omitempty"`
}

// PortalMonitorInput captures live page screenshot, structured DOM controls, and verified citizen facts.
type PortalMonitorInput struct {
	SchemeSlug       string                   `json:"scheme_slug"`
	SchemeName       string                   `json:"scheme_name"`
	OfficialURL      string                   `json:"official_url,omitempty"`
	MySchemeURL      string                   `json:"myscheme_url,omitempty"`
	CurrentURL       string                   `json:"current_url"`
	PageTitle        string                   `json:"page_title"`
	PageKind         string                   `json:"page_kind,omitempty"`
	StepNumber       int                      `json:"step_number"`
	ScreenshotBase64 string                   `json:"screenshot_base64,omitempty"`
	TextSample       string                   `json:"text_sample,omitempty"`
	CitizenProfile   map[string]any           `json:"citizen_profile"`
	Controls         []PortalMonitorControl   `json:"controls"`
	SearchBoxes      []PortalMonitorSearchBox `json:"search_boxes,omitempty"`
	Clickables       []PortalMonitorClickable `json:"clickables,omitempty"`
	History          []string                 `json:"history,omitempty"`
}

// PortalMonitorFill represents a semantically matched field fill suggested by the AI supervisor.
type PortalMonitorFill struct {
	ControlIndex int     `json:"control_index"`
	CanonicalKey string  `json:"canonical_key,omitempty"`
	Value        any     `json:"value"`
	Confidence   float64 `json:"confidence"`
	Reason       string  `json:"reason,omitempty"`
}

// PortalMonitorDecision returns the next safe action for the browser agent.
type PortalMonitorDecision struct {
	AIProvider          string              `json:"ai_provider"`
	Mode                string              `json:"mode"` // SEARCH | NAVIGATE | FILL | NEXT_STEP | PAUSE_FOR_HUMAN | SCROLL_DOWN | NO_FORM_YET
	PageSummary         string              `json:"page_summary"`
	SearchIndex         int                 `json:"search_index"`
	SearchQuery         string              `json:"search_query,omitempty"`
	ClickIndex          int                 `json:"click_index"`
	Fills               []PortalMonitorFill `json:"fills"`
	NextStepIndex       int                 `json:"next_step_index"`
	HumanGatesDetected  []string            `json:"human_gates_detected"`
	MissingFromProfile  []string            `json:"missing_from_profile"`
	UserMessage         string              `json:"user_message"`
	ShouldPauseForHuman bool                `json:"should_pause_for_human"`
	Reason              string              `json:"reason,omitempty"`
}

func monitorSystemPrompt() string {
	return `You are JanSahayak's Gemini Vision + DOM Browser Supervisor for Indian government welfare portals.
You receive:
1. A live screenshot of the currently open portal page (if attached), AND
2. Structured DOM JSON: scheme_name, scheme_slug, current_url, page_kind, citizen_profile (verified facts ONLY, including derived age, is_student, is_farmer, is_bpl, is_differently_abled, urban_rural, social_category, gender, state_name, annual_income_inr), controls[], search_boxes[], clickables[], and history[].

YOUR JOB: Actively steer the browser from ANY landing page, search portal, eligibility wizard, or unseen government form to fill all safe, verified fields and reach human gates without stalling!

STRICT SECURITY & TRUTHFULNESS RULES (NEVER VIOLATE):
1. NEVER fill, click, or bypass CAPTCHA, OTP (Mobile/Aadhaar/Email), raw 12-digit Aadhaar numbers, Passwords, Consent / Self-Declaration checkboxes, or Final Submit buttons. Any control with is_human_gate=true MUST NEVER appear in "fills".
2. NEVER invent values not supported by citizen_profile. If a required non-gate field genuinely has no verified answer in citizen_profile, add a clear human label to missing_from_profile.
3. NEVER tell the user to "review submitted form" when controls is empty or nothing has been submitted! Be 100% honest about what screen is actually shown.

DECISION MODES (pick ONE primary mode):
- "SEARCH": Use when on a portal homepage or search directory (such as myscheme.gov.in homepage or /search) where no scheme form is open yet AND a usable entry exists in search_boxes[] and history does not already show a search on this URL. Provide search_index and a crisp search_query for scheme_name (e.g. "PM-YASASVI" or scheme core title).
- "NAVIGATE": Use when on a landing page, search results page, or scheme info page with 0 fillable form controls, and a link/button in clickables[] clearly moves toward the scheme page, eligibility checker ("Find Schemes For You", "Check Eligibility"), registration, or login ("Apply Now", "Apply now", "Applicant Login", "New Registration", or a result link matching scheme_name). Avoid footer/social links ("FAQ", "Contact Us", "Visit UMANG" unless scheme specifically uses UMANG). Provide click_index.
- "FILL": Use when controls[] has unfilled non-gate fields that match citizen_profile (including computed age, gender, state, urban/rural, caste category, Yes/No eligibility questions, annual income, occupation, bank/address fields if verified).
  * For select/radio/button_option_group controls, ALWAYS set fills[].value to an EXACT option string present in control.options (or closest semantic option like "Other Backward Class (OBC)" for "OBC", "Yes"/"No" for booleans).
  * If this screen is part of a safe multi-step public wizard (e.g., MyScheme /find-scheme or JanSamarth eligibility steps) with NO unfilled human gates on the current screen and a clear safe Next/Continue button in clickables[], you may ALSO set next_step_index so the browser advances after filling! If ANY is_human_gate control is on the page (CAPTCHA/OTP/Consent/Submit), set next_step_index = -1 and should_pause_for_human = true.
- "NEXT_STEP": Use when all non-gate fields on the current wizard step are already filled, ZERO unfilled human gates block the page, and a safe Next/Continue button exists in clickables[] (never Final Submit).
- "PAUSE_FOR_HUMAN": Use when only human gates remain (CAPTCHA, OTP, Aadhaar, login password, consent checkbox, or final submit review) or missing_from_profile inputs are required from the user.
- "SCROLL_DOWN": Use if on a long landing page with 0 form controls and no obvious search/apply button visible in the current viewport.
- "NO_FORM_YET": Use if the page truly has no form controls and no further safe automatic navigation action.

Return ONLY valid JSON matching this schema:
{
  "mode": "SEARCH|NAVIGATE|FILL|NEXT_STEP|PAUSE_FOR_HUMAN|SCROLL_DOWN|NO_FORM_YET",
  "page_summary": "Short factual summary of what is visible on screen",
  "search_index": -1,
  "search_query": "",
  "click_index": -1,
  "fills": [
    {"control_index": 0, "canonical_key": "age", "value": "25", "confidence": 0.96, "reason": "Computed from citizen DOB"}
  ],
  "next_step_index": -1,
  "human_gates_detected": ["CAPTCHA"],
  "missing_from_profile": [],
  "user_message": "Honest, concise guidance for the citizen/operator",
  "should_pause_for_human": false,
  "reason": "Brief reasoning for this step"
}`
}

func buildMonitorUserJSON(input PortalMonitorInput) string {
	compact := input
	compact.ScreenshotBase64 = ""
	if len(compact.TextSample) > 1500 {
		compact.TextSample = compact.TextSample[:1500]
	}
	if len(compact.Controls) > 45 {
		compact.Controls = compact.Controls[:45]
	}
	if len(compact.Clickables) > 55 {
		compact.Clickables = compact.Clickables[:55]
	}
	if len(compact.SearchBoxes) > 10 {
		compact.SearchBoxes = compact.SearchBoxes[:10]
	}
	if len(compact.History) > 12 {
		compact.History = compact.History[len(compact.History)-12:]
	}
	raw, _ := json.Marshal(compact)
	return string(raw)
}

// MonitorPortalStep runs Gemini Vision + DOM supervision to guide navigation & unseen form filling.
func (g *LiveGeminiClient) MonitorPortalStep(ctx context.Context, input PortalMonitorInput) (*PortalMonitorDecision, error) {
	parts := make([]*genai.Part, 0, 2)
	if rawB64 := strings.TrimSpace(input.ScreenshotBase64); rawB64 != "" {
		rawB64 = strings.TrimPrefix(rawB64, "data:image/jpeg;base64,")
		rawB64 = strings.TrimPrefix(rawB64, "data:image/png;base64,")
		if imgBytes, err := base64.StdEncoding.DecodeString(rawB64); err == nil && len(imgBytes) > 0 {
			mime := "image/jpeg"
			if len(imgBytes) >= 4 && imgBytes[0] == 0x89 && imgBytes[1] == 0x50 {
				mime = "image/png"
			}
			parts = append(parts, genai.NewPartFromBytes(imgBytes, mime))
		}
	}
	parts = append(parts, genai.NewPartFromText("CURRENT LIVE PORTAL OBSERVATION & VERIFIED CITIZEN PROFILE:\n"+buildMonitorUserJSON(input)))

	temp := float32(0.15)
	cfg := &genai.GenerateContentConfig{
		Temperature:       &temp,
		ResponseMIMEType:  "application/json",
		SystemInstruction: genai.NewContentFromText(monitorSystemPrompt(), genai.RoleUser),
	}
	contents := []*genai.Content{
		genai.NewContentFromParts(parts, genai.RoleUser),
	}

	resp, err := g.generateWithRetry(ctx, g.generationModel, contents, cfg, 22*time.Second, 1)
	if err != nil {
		return nil, fmt.Errorf("gemini monitor portal step: %w", err)
	}

	dec := PortalMonitorDecision{
		SearchIndex:   -1,
		ClickIndex:    -1,
		NextStepIndex: -1,
	}
	if err := json.Unmarshal([]byte(cleanJSONBlock(resp.Text())), &dec); err != nil {
		return nil, fmt.Errorf("unmarshal portal monitor json: %w", err)
	}
	dec.AIProvider = "gemini-live (" + g.generationModel + ")"
	sanitizeMonitorDecision(&dec, input)
	return &dec, nil
}

// MonitorPortalStep delegates to the active AI client and degrades safely to smart heuristics on failure.
func (s *SwitchableClient) MonitorPortalStep(ctx context.Context, input PortalMonitorInput) (*PortalMonitorDecision, error) {
	s.mu.RLock()
	client := s.active
	fb := s.fallback
	s.mu.RUnlock()

	if pm, ok := client.(PortalMonitorClient); ok {
		dec, err := pm.MonitorPortalStep(ctx, input)
		if err == nil && dec != nil {
			sanitizeMonitorDecision(dec, input)
			return dec, nil
		}
		if err != nil {
			log.Printf("WARN live portal monitor (%s) failed (%v); degrading to heuristic monitor", client.ProviderName(), sanitizeGeminiErr(err))
		}
	}
	if pmFB, ok := fb.(PortalMonitorClient); ok {
		return pmFB.MonitorPortalStep(ctx, input)
	}
	return heuristicMonitorPortalStep("local-heuristic", input), nil
}

// MonitorPortalStep implements JSON portal monitoring on GroqClient.
func (g *GroqClient) MonitorPortalStep(ctx context.Context, input PortalMonitorInput) (*PortalMonitorDecision, error) {
	bodyBytes, _ := json.Marshal(map[string]any{
		"model":       g.model,
		"temperature": 0.15,
		"response_format": map[string]string{
			"type": "json_object",
		},
		"messages": []map[string]string{
			{"role": "system", "content": monitorSystemPrompt()},
			{"role": "user", "content": buildMonitorUserJSON(input)},
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.groq.com/openai/v1/chat/completions", bytes.NewReader(bodyBytes))
	if err != nil {
		return g.fallback.(PortalMonitorClient).MonitorPortalStep(ctx, input)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+g.apiKey)
	resp, err := g.http.Do(req)
	if err != nil {
		return heuristicMonitorPortalStep("local-heuristic", input), nil
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 300 {
		return heuristicMonitorPortalStep("local-heuristic", input), nil
	}
	var gResp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(raw, &gResp) != nil || len(gResp.Choices) == 0 {
		return heuristicMonitorPortalStep("local-heuristic", input), nil
	}
	dec := PortalMonitorDecision{SearchIndex: -1, ClickIndex: -1, NextStepIndex: -1}
	if err := json.Unmarshal([]byte(cleanJSONBlock(gResp.Choices[0].Message.Content)), &dec); err != nil {
		return heuristicMonitorPortalStep("local-heuristic", input), nil
	}
	dec.AIProvider = g.ProviderName()
	sanitizeMonitorDecision(&dec, input)
	return &dec, nil
}

// MonitorPortalStep implements JSON portal monitoring on OllamaClient.
func (o *OllamaClient) MonitorPortalStep(ctx context.Context, input PortalMonitorInput) (*PortalMonitorDecision, error) {
	reqBody, _ := json.Marshal(map[string]any{
		"model":  o.model,
		"prompt": monitorSystemPrompt() + "\n\nCONTEXT:\n" + buildMonitorUserJSON(input),
		"format": "json",
		"stream": false,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.baseURL+"/api/generate", bytes.NewReader(reqBody))
	if err != nil {
		return heuristicMonitorPortalStep("local-heuristic", input), nil
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := o.http.Do(req)
	if err != nil {
		return heuristicMonitorPortalStep("local-heuristic", input), nil
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 300 {
		return heuristicMonitorPortalStep("local-heuristic", input), nil
	}
	var olResp struct {
		Response string `json:"response"`
	}
	if json.Unmarshal(raw, &olResp) != nil {
		return heuristicMonitorPortalStep("local-heuristic", input), nil
	}
	dec := PortalMonitorDecision{SearchIndex: -1, ClickIndex: -1, NextStepIndex: -1}
	if json.Unmarshal([]byte(cleanJSONBlock(olResp.Response)), &dec) != nil {
		return heuristicMonitorPortalStep("local-heuristic", input), nil
	}
	dec.AIProvider = o.ProviderName()
	sanitizeMonitorDecision(&dec, input)
	return &dec, nil
}

// MonitorPortalStep provides smart deterministic supervision when Gemini API is not configured.
func (d *DemoFallbackClient) MonitorPortalStep(_ context.Context, input PortalMonitorInput) (*PortalMonitorDecision, error) {
	return heuristicMonitorPortalStep("local-heuristic", input), nil
}

func isHumanGateLabelOrCtrl(c PortalMonitorControl) bool {
	if c.IsHumanGate || c.HumanGateType != "" {
		return true
	}
	low := strings.ToLower(c.Label + " " + c.Name + " " + c.ID + " " + c.Placeholder + " " + c.Type)
	if strings.TrimSpace(strings.ToLower(c.Type)) == "password" {
		return true
	}
	for _, kw := range []string{
		"captcha", "capcha", "security code", "verification code",
		"otp", "one time password",
		"aadhaar", "aadhar", "uidai", "virtual id", "vid number",
		"password", "passcode", "mpin",
		"i hereby declare", "i understand and agree", "self declaration", "terms and conditions",
	} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

func isUnsafeSubmitOrAuthClickable(text string) bool {
	low := strings.ToLower(strings.TrimSpace(text))
	if low == "" {
		return true
	}
	for _, kw := range []string{
		"final submit", "confirm submit", "lock and submit", "lock application",
		"agree & submit", "declare & submit", "submit application", "submit form",
		"get otp", "send otp", "verify otp", "resend otp",
	} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return low == "submit" || low == "verify" || low == "login" || low == "sign in"
}

func sanitizeMonitorDecision(dec *PortalMonitorDecision, input PortalMonitorInput) {
	if dec == nil {
		return
	}
	dec.Mode = strings.ToUpper(strings.TrimSpace(dec.Mode))
	switch dec.Mode {
	case "SEARCH", "NAVIGATE", "FILL", "NEXT_STEP", "PAUSE_FOR_HUMAN", "SCROLL_DOWN", "NO_FORM_YET":
	default:
		dec.Mode = "NO_FORM_YET"
	}

	ctrlByIdx := make(map[int]PortalMonitorControl, len(input.Controls))
	unfilledGates := make([]string, 0)
	for _, c := range input.Controls {
		ctrlByIdx[c.Index] = c
		if isHumanGateLabelOrCtrl(c) && strings.TrimSpace(c.CurrentValue) == "" {
			gate := c.HumanGateType
			if gate == "" {
				gate = c.Label
			}
			if gate != "" {
				unfilledGates = append(unfilledGates, gate)
			}
		}
	}

	clickByIdx := make(map[int]PortalMonitorClickable, len(input.Clickables))
	for _, cl := range input.Clickables {
		clickByIdx[cl.Index] = cl
	}
	searchByIdx := make(map[int]PortalMonitorSearchBox, len(input.SearchBoxes))
	for _, sb := range input.SearchBoxes {
		searchByIdx[sb.Index] = sb
	}

	safeFills := make([]PortalMonitorFill, 0, len(dec.Fills))
	seenCtrl := make(map[int]bool)
	for _, f := range dec.Fills {
		if seenCtrl[f.ControlIndex] {
			continue
		}
		ctrl, ok := ctrlByIdx[f.ControlIndex]
		if !ok || isHumanGateLabelOrCtrl(ctrl) || ctrl.UserEdited {
			continue
		}
		valStr := strings.TrimSpace(fmt.Sprintf("%v", f.Value))
		if f.Value == nil || valStr == "" || valStr == "<nil>" {
			continue
		}
		// Never pass full 12-digit numeric Aadhaar strings into fill values.
		if twelveDigitsRe.MatchString(valStr) && strings.Contains(strings.ToLower(f.CanonicalKey+ctrl.Label), "aadhaar") {
			continue
		}
		seenCtrl[f.ControlIndex] = true
		safeFills = append(safeFills, f)
	}
	dec.Fills = safeFills

	if dec.Mode != "SEARCH" {
		dec.SearchIndex = -1
		dec.SearchQuery = ""
	} else if _, ok := searchByIdx[dec.SearchIndex]; !ok || strings.TrimSpace(dec.SearchQuery) == "" {
		dec.Mode = "NO_FORM_YET"
		dec.SearchIndex = -1
	}

	if dec.Mode != "NAVIGATE" {
		dec.ClickIndex = -1
	} else if _, ok := clickByIdx[dec.ClickIndex]; !ok {
		dec.Mode = "NO_FORM_YET"
		dec.ClickIndex = -1
	}

	if dec.NextStepIndex >= 0 {
		cl, ok := clickByIdx[dec.NextStepIndex]
		if !ok || len(unfilledGates) > 0 || isUnsafeSubmitOrAuthClickable(cl.Text) {
			dec.NextStepIndex = -1
		}
	}
	if len(unfilledGates) > 0 && len(dec.HumanGatesDetected) == 0 {
		dec.HumanGatesDetected = unfilledGates
	}
	if len(unfilledGates) > 0 && dec.Mode == "NEXT_STEP" {
		dec.Mode = "PAUSE_FOR_HUMAN"
		dec.ShouldPauseForHuman = true
	}

	// Never hallucinate "submitted form" review when zero controls were detected or filled.
	lowMsg := strings.ToLower(dec.UserMessage)
	if len(input.Controls) == 0 && (strings.Contains(lowMsg, "submitted form") || strings.Contains(lowMsg, "all eligible fields filled")) {
		dec.UserMessage = "Opened portal page; navigating or scanning for scheme application controls."
	}
}

var (
	twelveDigitsRe = regexp.MustCompile(`\b\d{12}\b`)
	ageRangeRe     = regexp.MustCompile(`(\d{1,3})\s*(?:-|to|–)\s*(\d{1,3})`)
	numExtractRe   = regexp.MustCompile(`\d+(?:\.\d+)?`)
)

func buildCleanSearchQuery(schemeName, schemeSlug string) string {
	s := strings.TrimSpace(schemeName)
	if s == "" || strings.EqualFold(s, schemeSlug) {
		s = strings.ReplaceAll(strings.TrimSpace(schemeSlug), "-", " ")
	}
	// Trim parentheticals or subtitle noise so portal search finds exact scheme cards cleanly.
	if idx := strings.Index(s, "("); idx > 4 {
		s = strings.TrimSpace(s[:idx])
	}
	if idx := strings.Index(s, ":"); idx > 4 {
		prefix := strings.TrimSpace(s[:idx])
		if len(prefix) >= 4 {
			return prefix
		}
	}
	words := strings.Fields(s)
	if len(words) > 5 {
		words = words[:5]
	}
	return strings.Join(words, " ")
}

func heuristicMonitorPortalStep(provider string, input PortalMonitorInput) *PortalMonitorDecision {
	dec := &PortalMonitorDecision{
		AIProvider:         provider,
		SearchIndex:        -1,
		ClickIndex:         -1,
		NextStepIndex:      -1,
		HumanGatesDetected: []string{},
		MissingFromProfile: []string{},
	}

	nonGateControls := make([]PortalMonitorControl, 0)
	humanGateControls := make([]PortalMonitorControl, 0)
	for _, c := range input.Controls {
		if isHumanGateLabelOrCtrl(c) {
			humanGateControls = append(humanGateControls, c)
			gate := c.HumanGateType
			if gate == "" {
				gate = c.Label
			}
			if strings.TrimSpace(c.CurrentValue) == "" && gate != "" {
				dec.HumanGatesDetected = append(dec.HumanGatesDetected, gate)
			}
		} else {
			nonGateControls = append(nonGateControls, c)
		}
	}

	// 1. Try semantic matching on all unfilled non-gate controls (including Age, Yes/No, filter radios, unseen labels).
	missing := make([]string, 0)
	for _, c := range nonGateControls {
		if strings.TrimSpace(c.CurrentValue) != "" || c.UserEdited {
			continue
		}
		key, val, conf, reason := semanticMatchControlFromProfile(c, input.CitizenProfile)
		if val != nil {
			dec.Fills = append(dec.Fills, PortalMonitorFill{
				ControlIndex: c.Index,
				CanonicalKey: key,
				Value:        val,
				Confidence:   conf,
				Reason:       reason,
			})
		} else if c.Required && strings.TrimSpace(c.Label) != "" {
			missing = append(missing, c.Label)
		}
	}
	dec.MissingFromProfile = missing

	// Find safe progression button ("Next", "Continue", "Save & Next", etc.) for multi-step public wizards.
	safeNextIdx := -1
	for _, cl := range input.Clickables {
		low := strings.ToLower(strings.TrimSpace(cl.Text))
		if isUnsafeSubmitOrAuthClickable(low) {
			continue
		}
		if low == "next" || low == "next step" || low == "continue" || low == "proceed" ||
			low == "save & next" || low == "save and next" || low == "save & continue" ||
			strings.HasPrefix(low, "next ") || strings.Contains(low, "next ->") ||
			(strings.Contains(low, "check eligibility") && len(nonGateControls) > 0) {
			safeNextIdx = cl.Index
			break
		}
	}

	if len(dec.Fills) > 0 {
		dec.Mode = "FILL"
		dec.PageSummary = fmt.Sprintf("Matched %d verified field(s) on %s", len(dec.Fills), safeTitle(input.PageTitle, input.CurrentURL))
		if len(humanGateControls) == 0 && safeNextIdx >= 0 && len(missing) == 0 {
			dec.NextStepIndex = safeNextIdx
			dec.UserMessage = fmt.Sprintf("Filled %d field(s) from verified profile and advancing to next step.", len(dec.Fills))
		} else if len(dec.HumanGatesDetected) > 0 {
			dec.ShouldPauseForHuman = true
			dec.UserMessage = fmt.Sprintf("Filled %d safe field(s). Please complete manual gate(s): %s.", len(dec.Fills), strings.Join(dec.HumanGatesDetected, ", "))
		} else {
			dec.UserMessage = fmt.Sprintf("Filled %d field(s) from verified profile.", len(dec.Fills))
		}
		sanitizeMonitorDecision(dec, input)
		return dec
	}

	// If page has non-gate controls, none need filling right now, no human gates block, and a safe Next button exists -> advance!
	if len(nonGateControls) > 0 && len(dec.HumanGatesDetected) == 0 && safeNextIdx >= 0 && len(missing) == 0 {
		dec.Mode = "NEXT_STEP"
		dec.NextStepIndex = safeNextIdx
		dec.PageSummary = fmt.Sprintf("Step fields complete on %s; advancing wizard.", safeTitle(input.PageTitle, input.CurrentURL))
		dec.UserMessage = "Advancing to the next form step automatically."
		dec.Reason = "All visible step fields populated and no human gate blocks Next"
		sanitizeMonitorDecision(dec, input)
		return dec
	}

	// If page only has unfilled human gates (CAPTCHA/OTP/Aadhaar/Consent/Submit), pause cleanly.
	if len(dec.HumanGatesDetected) > 0 {
		dec.Mode = "PAUSE_FOR_HUMAN"
		dec.ShouldPauseForHuman = true
		dec.PageSummary = fmt.Sprintf("Waiting for human verification on %s", safeTitle(input.PageTitle, input.CurrentURL))
		dec.UserMessage = fmt.Sprintf("Citizen verification needed: %s.", strings.Join(dec.HumanGatesDetected, ", "))
		sanitizeMonitorDecision(dec, input)
		return dec
	}

	// 2. No active form controls filled/waiting -> actively NAVIGATE or SEARCH!
	alreadySearchedURL := false
	for _, h := range input.History {
		if strings.Contains(h, "SEARCH:"+input.CurrentURL) {
			alreadySearchedURL = true
			break
		}
	}

	schemeQuery := buildCleanSearchQuery(input.SchemeName, input.SchemeSlug)
	schemeTokens := significantTokens(schemeQuery + " " + strings.ReplaceAll(input.SchemeSlug, "-", " "))
	lowCurURL := strings.ToLower(input.CurrentURL)

	// On search results page (or catalog page), first check clickables for a matching scheme card/result link.
	bestClickIdx := -1
	bestClickScore := 0
	for _, cl := range input.Clickables {
		lowText := strings.ToLower(cl.Text)
		lowHref := strings.ToLower(cl.Href)
		if isNavJunkClickable(lowText, lowHref) {
			continue
		}
		score := 0
		if input.SchemeSlug != "" && strings.Contains(lowHref, "/schemes/"+strings.ToLower(input.SchemeSlug)) {
			score += 120
		}
		if strings.Contains(lowHref, "/schemes/") && len(schemeTokens) > 0 {
			hits := 0
			for _, tok := range schemeTokens {
				if strings.Contains(lowText, tok) || strings.Contains(lowHref, tok) {
					hits++
				}
			}
			if hits > 0 {
				score += 45 + hits*20
			}
		}
		for _, kw := range []string{
			"apply now", "apply online", "online application", "proceed to apply",
			"new registration", "new farmer registration", "farmer corner",
			"applicant login", "otr", "enroll", "enrol",
		} {
			if strings.Contains(lowText, kw) || strings.Contains(lowHref, strings.ReplaceAll(kw, " ", "-")) {
				score += 48
			}
		}
		for _, kw := range []string{
			"find schemes for you", "check eligibility", "eligibility",
		} {
			if strings.Contains(lowText, kw) || strings.Contains(lowHref, strings.ReplaceAll(kw, " ", "-")) {
				score += 35
			}
		}
		// Match scheme words in generic CTAs/cards
		for _, tok := range schemeTokens {
			if len(tok) >= 4 && strings.Contains(lowText, tok) {
				score += 12
			}
		}
		// Avoid clicking generic Sign In on MyScheme homepage before searching!
		if strings.Contains(lowCurURL, "myscheme.gov.in") && (lowText == "sign in" || lowText == "login") {
			score -= 50
		}
		if score > bestClickScore {
			bestClickScore = score
			bestClickIdx = cl.Index
		}
	}

	// If a direct scheme card/result/apply CTA matches strongly (score >= 45), click it!
	if bestClickIdx >= 0 && bestClickScore >= 45 {
		dec.Mode = "NAVIGATE"
		dec.ClickIndex = bestClickIdx
		dec.PageSummary = fmt.Sprintf("Navigating from %s toward %s", safeTitle(input.PageTitle, input.CurrentURL), safeTitle(input.SchemeName, input.SchemeSlug))
		dec.UserMessage = fmt.Sprintf("Clicking %q to reach the scheme application.", input.Clickables[clampIdx(bestClickIdx, len(input.Clickables))].Text)
		dec.Reason = fmt.Sprintf("High-confidence navigation match (score=%d)", bestClickScore)
		sanitizeMonitorDecision(dec, input)
		return dec
	}

	// Otherwise, if there is a visible search trigger/input (e.g. MyScheme header search or /search box) and we haven't searched on this URL yet -> SEARCH!
	if len(input.SearchBoxes) > 0 && !alreadySearchedURL && schemeQuery != "" {
		bestSB := input.SearchBoxes[0]
		for _, sb := range input.SearchBoxes {
			lowSB := strings.ToLower(sb.Label + " " + sb.Placeholder + " " + sb.Name + " " + sb.ID)
			if strings.Contains(lowSB, "scheme") || strings.Contains(lowSB, "query") || sb.Name == "query" {
				bestSB = sb
				break
			}
		}
		dec.Mode = "SEARCH"
		dec.SearchIndex = bestSB.Index
		dec.SearchQuery = schemeQuery
		dec.PageSummary = fmt.Sprintf("Searching %s for %q", safeTitle(input.PageTitle, input.CurrentURL), schemeQuery)
		dec.UserMessage = fmt.Sprintf("Searching portal for %q...", schemeQuery)
		dec.Reason = "Portal homepage/search screen has search box and no application form yet"
		sanitizeMonitorDecision(dec, input)
		return dec
	}

	// Fallback click on best available CTA (score >= 25), e.g., "Find Schemes For You", "Apply", "Register".
	if bestClickIdx >= 0 && bestClickScore >= 25 {
		dec.Mode = "NAVIGATE"
		dec.ClickIndex = bestClickIdx
		dec.PageSummary = fmt.Sprintf("Opening scheme flow from %s", safeTitle(input.PageTitle, input.CurrentURL))
		dec.UserMessage = fmt.Sprintf("Navigating via %q...", input.Clickables[clampIdx(bestClickIdx, len(input.Clickables))].Text)
		dec.Reason = fmt.Sprintf("Portal navigation CTA (score=%d)", bestClickScore)
		sanitizeMonitorDecision(dec, input)
		return dec
	}

	// Honest NO_FORM_YET — never fake submission review!
	dec.Mode = "NO_FORM_YET"
	dec.ShouldPauseForHuman = true
	dec.PageSummary = fmt.Sprintf("Viewing %s (%s)", safeTitle(input.PageTitle, input.CurrentURL), input.PageKind)
	dec.UserMessage = "No auto-fillable application form fields detected on this screen yet. Open the scheme's Apply / Login page in the viewport and click Re-Scan & Fill."
	dec.Reason = "No fillable non-gate controls or navigation triggers matched"
	return dec
}

func clampIdx(idx, length int) int {
	if idx < 0 || idx >= length {
		return 0
	}
	return idx
}

func isNavJunkClickable(lowText, lowHref string) bool {
	if lowText == "" && lowHref == "" {
		return true
	}
	if strings.HasPrefix(lowHref, "mailto:") || strings.HasPrefix(lowHref, "tel:") {
		return true
	}
	for _, bad := range []string{
		"faq", "frequently asked", "contact us", "privacy policy", "terms of use",
		"disclaimer", "accessibility", "copyright", "facebook", "twitter", "youtube",
		"instagram", "linkedin", "skip to main", "screen reader", "english", "hindi",
		"sign out", "logout", "visit umang",
	} {
		if strings.Contains(lowText, bad) {
			return true
		}
	}
	return false
}

func significantTokens(s string) []string {
	stop := map[string]bool{
		"and": true, "for": true, "the": true, "of": true, "to": true,
		"in": true, "on": true, "scheme": true, "yojana": true, "portal": true,
		"ministry": true, "government": true, "india": true,
	}
	parts := regexp.MustCompile(`[a-z0-9]+`).FindAllString(strings.ToLower(s), -1)
	out := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, p := range parts {
		if len(p) >= 3 && !stop[p] && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func semanticMatchControlFromProfile(c PortalMonitorControl, profile map[string]any) (string, any, float64, string) {
	if len(profile) == 0 {
		return "", nil, 0, ""
	}
	hint := strings.ToLower(strings.TrimSpace(c.Label + " " + c.Description + " " + c.Placeholder + " " + c.Name + " " + c.ID + " " + c.CanonicalHint))

	// Check option helpers for boolean/choice controls
	yesOpt, noOpt := findYesNoOptions(c.Options)
	hasYesNo := yesOpt != "" && noOpt != ""

	pickBool := func(profileKey string, reason string) (string, any, float64, string) {
		v, ok := asBool(profile[profileKey])
		if !ok {
			return "", nil, 0, ""
		}
		if hasYesNo {
			if v {
				return profileKey, yesOpt, 0.94, reason
			}
			return profileKey, noOpt, 0.94, reason
		}
		if c.Type == "checkbox" {
			return profileKey, v, 0.92, reason
		}
		if v {
			return profileKey, "Yes", 0.90, reason
		}
		return profileKey, "No", 0.90, reason
	}

	// Age calculation / matching (handles MyScheme "and your age is [select 1..115] years" + arbitrary "Completed Age")
	if isAgeQuestion(hint, c) {
		ageNum, hasAge := 0, false
		if rawAge, ok := profile["age"]; ok {
			if n, err := strconv.Atoi(strings.TrimSpace(fmt.Sprintf("%v", rawAge))); err == nil {
				ageNum, hasAge = n, true
			}
		} else if dobStr, ok := nonEmptyStr(profile["dob"]); ok {
			ageNum, hasAge = computeAgeFromDOB(dobStr)
		}
		if hasAge && ageNum >= 1 && ageNum <= 120 {
			if len(c.Options) > 0 {
				if opt := matchAgeOption(ageNum, c.Options); opt != "" {
					return "age", opt, 0.97, "Computed age from verified Date of Birth"
				}
			} else {
				return "age", fmt.Sprintf("%d", ageNum), 0.97, "Computed age from verified Date of Birth"
			}
		}
	}

	// Boolean / Yes-No eligibility filters
	if strings.Contains(hint, "differently abled") || strings.Contains(hint, "person with disability") || strings.Contains(hint, "divyang") || strings.Contains(hint, "handicapped") || strings.Contains(hint, "pwd") {
		if k, v, cf, rs := pickBool("is_differently_abled", "Matched verified disability status"); v != nil {
			return k, v, cf, rs
		}
	}
	if strings.Contains(hint, "minority") {
		if k, v, cf, rs := pickBool("is_minority", "Matched verified minority status"); v != nil {
			return k, v, cf, rs
		}
	}
	if strings.Contains(hint, "are you a student") || strings.Contains(hint, "currently studying") || strings.Contains(hint, "pursuing studies") || strings.Contains(hint, "formal education") || ((strings.Contains(hint, "student") || strings.Contains(hint, "enrolled")) && hasYesNo) {
		if k, v, cf, rs := pickBool("is_student", "Derived student status from verified occupation/education"); v != nil {
			return k, v, cf, rs
		}
	}
	if strings.Contains(hint, "bpl") || strings.Contains(hint, "below poverty line") || strings.Contains(hint, "antyodaya") {
		if k, v, cf, rs := pickBool("is_bpl", "Derived BPL status from verified ration/BPL record"); v != nil {
			return k, v, cf, rs
		}
	}
	if strings.Contains(hint, "government employee") || strings.Contains(hint, "govt employee") || strings.Contains(hint, "sarkari") {
		if k, v, cf, rs := pickBool("is_govt_employee", "Matched verified employment exclusion answer"); v != nil {
			return k, v, cf, rs
		}
	}
	if (strings.Contains(hint, "farmer") || strings.Contains(hint, "cultivator") || strings.Contains(hint, "engaged in agriculture")) && hasYesNo {
		if k, v, cf, rs := pickBool("is_farmer", "Derived farmer status from verified occupation/land record"); v != nil {
			return k, v, cf, rs
		}
	}
	if strings.Contains(hint, "epfo") {
		if k, v, cf, rs := pickBool("epfo_member", "Matched EPFO membership from profile"); v != nil {
			return k, v, cf, rs
		}
	}
	if strings.Contains(hint, "esic") {
		if k, v, cf, rs := pickBool("esic_member", "Matched ESIC membership from profile"); v != nil {
			return k, v, cf, rs
		}
	}
	if strings.Contains(hint, "ex-serviceman") || strings.Contains(hint, "ex serviceman") {
		if k, v, cf, rs := pickBool("is_ex_serviceman", "Matched ex-serviceman profile attribute"); v != nil {
			return k, v, cf, rs
		}
	}
	if strings.Contains(hint, "class 8") || strings.Contains(hint, "8th pass") {
		if k, v, cf, rs := pickBool("passed_class_8", "Matched education profile"); v != nil {
			return k, v, cf, rs
		}
	}
	if strings.Contains(hint, "bank account") && hasYesNo {
		if k, v, cf, rs := pickBool("has_bank_account", "Verified bank account present in vault/profile"); v != nil {
			return k, v, cf, rs
		}
	}
	if strings.Contains(hint, "ration card") && hasYesNo {
		if k, v, cf, rs := pickBool("has_ration_card", "Verified ration card present in profile"); v != nil {
			return k, v, cf, rs
		}
	}

	// Categorical / Text fields
	if strings.Contains(hint, "gender") || strings.Contains(hint, "you are a") {
		if g, ok := nonEmptyStr(profile["gender"]); ok {
			if opt := matchBestOption(g, c.Options); opt != "" {
				return "gender", opt, 0.97, "Matched verified gender"
			}
			if len(c.Options) == 0 {
				return "gender", g, 0.95, "Matched verified gender"
			}
		}
	}
	if strings.Contains(hint, "area of residence") || strings.Contains(hint, "urban") || strings.Contains(hint, "rural") {
		if ur, ok := nonEmptyStr(profile["urban_rural"]); ok {
			if opt := matchBestOption(ur, c.Options); opt != "" {
				return "urban_rural", opt, 0.96, "Matched residence area"
			}
			if len(c.Options) == 0 {
				return "urban_rural", ur, 0.94, "Matched residence area"
			}
		}
	}
	if strings.Contains(hint, "caste") || strings.Contains(hint, "social category") || strings.Contains(hint, "you belong to") || strings.Contains(hint, "community") {
		cat, ok := nonEmptyStr(profile["caste_category"])
		if !ok {
			cat, ok = nonEmptyStr(profile["social_category"])
		}
		if ok {
			if opt := matchCasteOption(cat, c.Options); opt != "" {
				return "caste_category", opt, 0.95, "Matched verified social/caste category"
			}
			if len(c.Options) == 0 {
				return "caste_category", cat, 0.93, "Matched verified social/caste category"
			}
		}
	}
	if strings.Contains(hint, "state") && !strings.Contains(hint, "statement") && !strings.Contains(hint, "estate") {
		for _, k := range []string{"state_name", "state_code", "state_abbr"} {
			if st, ok := nonEmptyStr(profile[k]); ok {
				if len(c.Options) > 0 {
					if opt := matchBestOption(st, c.Options); opt != "" {
						return "state_code", opt, 0.96, "Matched verified domicile state"
					}
				} else {
					return "state_code", st, 0.92, "Matched verified domicile state"
				}
			}
		}
	}
	if strings.Contains(hint, "district") && !strings.Contains(hint, "sub") {
		if dist, ok := nonEmptyStr(profile["district"]); ok {
			if len(c.Options) > 0 {
				if opt := matchBestOption(dist, c.Options); opt != "" {
					return "district", opt, 0.95, "Matched verified district"
				}
			} else {
				return "district", dist, 0.95, "Matched verified district"
			}
		}
	}
	if (strings.Contains(hint, "annual") && strings.Contains(hint, "income")) ||
		strings.Contains(hint, "family income") ||
		strings.Contains(hint, "household income") ||
		strings.Contains(hint, "gross earnings") ||
		strings.Contains(hint, "yearly earnings") ||
		strings.Contains(hint, "yearly income") ||
		strings.Contains(hint, "annual earnings") {
		if inc, ok := profile["annual_income_inr"]; ok && fmt.Sprintf("%v", inc) != "" {
			if len(c.Options) > 0 {
				if opt := matchIncomeOption(inc, c.Options); opt != "" {
					return "annual_income_inr", opt, 0.92, "Matched verified annual family income"
				}
			} else {
				return "annual_income_inr", fmt.Sprintf("%v", inc), 0.95, "Matched verified annual family income"
			}
		}
	}
	if strings.Contains(hint, "date of birth") || strings.Contains(hint, "dob") || strings.Contains(hint, "birth date") {
		if dob, ok := nonEmptyStr(profile["dob"]); ok && c.Type == "date" {
			return "dob", dob, 0.96, "Matched verified DOB"
		}
		if dobDmy, ok := nonEmptyStr(profile["dob_ddmmyyyy"]); ok {
			return "dob", dobDmy, 0.94, "Matched verified DOB"
		}
		if dob, ok := nonEmptyStr(profile["dob"]); ok {
			return "dob", dob, 0.94, "Matched verified DOB"
		}
	}
	if strings.Contains(hint, "mobile") || strings.Contains(hint, "phone") {
		if mob, ok := nonEmptyStr(profile["mobile_number"]); ok {
			return "mobile_number", mob, 0.97, "Matched verified mobile number"
		}
	}
	if strings.Contains(hint, "email") || strings.Contains(hint, "e-mail") {
		if em, ok := nonEmptyStr(profile["email"]); ok {
			return "email", em, 0.96, "Matched profile email"
		}
	}
	if strings.Contains(hint, "father") || strings.Contains(hint, "guardian") || strings.Contains(hint, "spouse") {
		if f, ok := nonEmptyStr(profile["father_or_spouse_name"]); ok {
			return "father_or_spouse_name", f, 0.94, "Matched parent/guardian name"
		}
	}
	if strings.Contains(hint, "applicant name") || strings.Contains(hint, "full name") || (strings.Contains(hint, "name") && !strings.Contains(hint, "bank") && !strings.Contains(hint, "scheme") && !strings.Contains(hint, "business") && !strings.Contains(hint, "course") && !strings.Contains(hint, "institution") && !strings.Contains(hint, "father")) {
		if nm, ok := nonEmptyStr(profile["full_name"]); ok {
			return "full_name", nm, 0.95, "Matched verified citizen full name"
		}
	}
	if strings.Contains(hint, "pin code") || strings.Contains(hint, "pincode") || strings.Contains(hint, "postal") {
		if pin, ok := nonEmptyStr(profile["pin_code"]); ok {
			return "pin_code", pin, 0.95, "Matched verified PIN code"
		}
	}
	if strings.Contains(hint, "address") {
		if addr, ok := nonEmptyStr(profile["residential_address"]); ok {
			return "residential_address", addr, 0.93, "Matched verified residential address"
		}
	}
	if strings.Contains(hint, "course") || strings.Contains(hint, "stream") || strings.Contains(hint, "degree") {
		if crs, ok := nonEmptyStr(profile["course_name"]); ok {
			if len(c.Options) > 0 {
				if opt := matchBestOption(crs, c.Options); opt != "" {
					return "course_name", opt, 0.90, "Matched course from education profile"
				}
			} else {
				return "course_name", crs, 0.90, "Matched course from education profile"
			}
		}
	}
	if strings.Contains(hint, "institution") || strings.Contains(hint, "college") || strings.Contains(hint, "school") {
		if inst, ok := nonEmptyStr(profile["institution_name"]); ok {
			return "institution_name", inst, 0.90, "Matched school/college from profile"
		}
	}
	if strings.Contains(hint, "occupation") || strings.Contains(hint, "profession") {
		if occ, ok := nonEmptyStr(profile["occupation"]); ok {
			if len(c.Options) > 0 {
				if opt := matchBestOption(occ, c.Options); opt != "" {
					return "occupation", opt, 0.90, "Matched occupation from profile"
				}
			} else {
				return "occupation", occ, 0.90, "Matched occupation from profile"
			}
		}
	}
	return "", nil, 0, ""
}

func computeAgeFromDOB(dob string) (int, bool) {
	s := strings.TrimSpace(dob)
	var t time.Time
	var err error
	for _, layout := range []string{"2006-01-02", "02-01-2006", "02/01/2006"} {
		t, err = time.Parse(layout, s)
		if err == nil {
			break
		}
	}
	if err != nil {
		return 0, false
	}
	now := time.Now()
	age := now.Year() - t.Year()
	if now.Month() < t.Month() || (now.Month() == t.Month() && now.Day() < t.Day()) {
		age--
	}
	if age < 0 || age > 120 {
		return 0, false
	}
	return age, true
}

func isAgeQuestion(hint string, c PortalMonitorControl) bool {
	if (strings.Contains(hint, "age") && !strings.Contains(hint, "village") && !strings.Contains(hint, "percentage") && !strings.Contains(hint, "average") && !strings.Contains(hint, "mortgage") && !strings.Contains(hint, "storage")) ||
		strings.Contains(hint, "years elapsed since birth") ||
		strings.Contains(hint, "years since birth") {
		return true
	}
	// MyScheme age <select> often renders options ["1", "2", ... "115"] even with sparse label.
	if len(c.Options) >= 50 {
		hasOne, hasFifty := false, false
		for _, o := range c.Options {
			t := strings.TrimSpace(o)
			if t == "1" {
				hasOne = true
			} else if t == "50" {
				hasFifty = true
			}
		}
		if hasOne && hasFifty {
			return true
		}
	}
	return false
}

func findYesNoOptions(options []string) (string, string) {
	var yesOpt, noOpt string
	for _, opt := range options {
		low := strings.ToLower(strings.TrimSpace(opt))
		if low == "yes" || strings.HasPrefix(low, "yes ") || strings.HasPrefix(low, "yes,") {
			if yesOpt == "" {
				yesOpt = opt
			}
		} else if low == "no" || strings.HasPrefix(low, "no ") || strings.HasPrefix(low, "no,") {
			if noOpt == "" {
				noOpt = opt
			}
		}
	}
	return yesOpt, noOpt
}

func asBool(v any) (bool, bool) {
	switch tv := v.(type) {
	case bool:
		return tv, true
	case string:
		low := strings.ToLower(strings.TrimSpace(tv))
		if low == "true" || low == "yes" || low == "1" {
			return true, true
		}
		if low == "false" || low == "no" || low == "0" {
			return false, true
		}
	}
	return false, false
}

func nonEmptyStr(v any) (string, bool) {
	if v == nil {
		return "", false
	}
	s := strings.TrimSpace(fmt.Sprintf("%v", v))
	if s == "" || s == "<nil>" {
		return "", false
	}
	return s, true
}

func matchAgeOption(age int, options []string) string {
	target := strconv.Itoa(age)
	for _, opt := range options {
		t := strings.TrimSpace(opt)
		if t == target || strings.EqualFold(t, target+" years") || strings.EqualFold(t, target+" yrs") {
			return opt
		}
	}
	for _, opt := range options {
		if m := ageRangeRe.FindStringSubmatch(opt); len(m) == 3 {
			lo, err1 := strconv.Atoi(m[1])
			hi, err2 := strconv.Atoi(m[2])
			if err1 == nil && err2 == nil && age >= lo && age <= hi {
				return opt
			}
		}
	}
	return ""
}

func matchCasteOption(cat string, options []string) string {
	if len(options) == 0 {
		return ""
	}
	if opt := matchBestOption(cat, options); opt != "" {
		return opt
	}
	up := strings.ToUpper(strings.TrimSpace(cat))
	aliases := map[string][]string{
		"OBC":     {"other backward class", "obc"},
		"SC":      {"scheduled caste", "(sc)", "sc/st"},
		"ST":      {"scheduled tribe", "(st)", "sc/st"},
		"GENERAL": {"general", "unreserved", "ur"},
		"EWS":     {"economically weaker", "ews", "general"},
		"DNT":     {"de-notified", "dnt", "nomadic"},
	}
	for _, alias := range aliases[up] {
		for _, opt := range options {
			if strings.Contains(strings.ToLower(opt), alias) {
				return opt
			}
		}
	}
	return ""
}

func matchIncomeOption(inc any, options []string) string {
	numStr := strings.ReplaceAll(fmt.Sprintf("%v", inc), ",", "")
	val, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return ""
	}
	for _, opt := range options {
		low := strings.ToLower(strings.ReplaceAll(opt, ",", ""))
		nums := numExtractRe.FindAllString(low, -1)
		if len(nums) == 0 {
			continue
		}
		if len(nums) >= 2 {
			lo, _ := strconv.ParseFloat(nums[0], 64)
			hi, _ := strconv.ParseFloat(nums[1], 64)
			if strings.Contains(low, "lakh") || strings.Contains(low, "lac") {
				lo *= 100000
				hi *= 100000
			}
			if val >= lo && val <= hi {
				return opt
			}
		} else if len(nums) == 1 {
			bound, _ := strconv.ParseFloat(nums[0], 64)
			if strings.Contains(low, "lakh") || strings.Contains(low, "lac") {
				bound *= 100000
			}
			if (strings.Contains(low, "below") || strings.Contains(low, "less") || strings.Contains(low, "upto") || strings.Contains(low, "under") || strings.Contains(low, "<")) && val <= bound {
				return opt
			}
			if (strings.Contains(low, "above") || strings.Contains(low, "more") || strings.Contains(low, ">")) && val > bound {
				return opt
			}
		}
	}
	return ""
}

func matchBestOption(target string, options []string) string {
	lowTarget := strings.ToLower(strings.TrimSpace(target))
	if lowTarget == "" || len(options) == 0 {
		return ""
	}
	for _, opt := range options {
		if strings.EqualFold(strings.TrimSpace(opt), lowTarget) {
			return opt
		}
	}
	for _, opt := range options {
		lowOpt := strings.ToLower(strings.TrimSpace(opt))
		if lowOpt == "" || lowOpt == "--" || strings.HasPrefix(lowOpt, "select") || strings.HasPrefix(lowOpt, "choose") {
			continue
		}
		if strings.Contains(lowOpt, lowTarget) || strings.Contains(lowTarget, lowOpt) {
			return opt
		}
	}
	return ""
}

func safeTitle(primary, fallback string) string {
	if strings.TrimSpace(primary) != "" {
		return strings.TrimSpace(primary)
	}
	return strings.TrimSpace(fallback)
}
