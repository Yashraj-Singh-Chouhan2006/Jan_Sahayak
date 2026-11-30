package gemini

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/i18n"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/ocr"
	"google.golang.org/genai"
)

// OCRExtractionResult holds structured fields returned by Gemini Vision OCR or local OCR fallback.
type OCRExtractionResult struct {
	DetectedDocType  string             `json:"detected_doc_type"`
	ImageQuality     string             `json:"image_quality"`
	QualityReason    string             `json:"quality_reason,omitempty"`
	IssuedAt         string             `json:"issued_at,omitempty"`
	ExpiresAt        string             `json:"expires_at,omitempty"`
	ExtractedFields  map[string]any     `json:"extracted_fields"`
	FieldConfidences map[string]float64 `json:"field_confidences"`
}

// VaultSnapshot summarizes a citizen's pre-uploaded documents and profile for the agent.
type VaultSnapshot struct {
	CitizenID          string                     `json:"citizen_id"`
	FullName           string                     `json:"full_name"`
	StateCode          string                     `json:"state_code"`
	District           string                     `json:"district"`
	UploadedDocTypes   []string                   `json:"uploaded_doc_types"`
	ProfileData        map[string]any             `json:"profile_data"`
	ValidationWarnings []models.ValidationWarning `json:"validation_warnings"`
}

// AgentPromptInput provides grounded RAG chunks, vault snapshot, and conversation context.
type AgentPromptInput struct {
	Transcript       string
	Language         string
	ActiveSchemeSlug string
	IsContinuation   bool
	Vault            VaultSnapshot
	CollectedAnswers map[string]any
	ExplicitAnswers  map[string]any
	RetrievedChunks  []models.SchemeChunk
	CandidateSchemes []models.Scheme
	History          []models.ConversationTurn
}

// AgentLLMOutput is the structured decision returned by the RAG Voice Orchestrator LLM.
type AgentLLMOutput struct {
	Intent            string                       `json:"intent"`
	TargetSchemeSlug  string                       `json:"target_scheme_slug"`
	ReplyLocalized    string                       `json:"reply_localized"`
	ReplyHi           string                       `json:"reply_hi"`
	ReplyEn           string                       `json:"reply_en"`
	SpeechText        string                       `json:"speech_text"`
	ExtractedAnswers  map[string]any               `json:"extracted_answers"`
	MatchedSchemes    []models.MatchedSchemeResult `json:"matched_schemes"`
	FollowUpQuestions []models.FollowUpQuestion    `json:"follow_up_questions"`
	ShouldAutofill    bool                         `json:"should_autofill"`
	ShouldSubmit      bool                         `json:"should_submit"`
}

// AIClient abstracts Gemini API calls so LiveGeminiClient and DemoFallbackClient share one contract.
type AIClient interface {
	ProviderName() string
	EmbedText(ctx context.Context, text string) ([]float32, error)
	ExtractDocumentOCR(ctx context.Context, filename, mimeType string, data []byte, docTypeHint string) (*OCRExtractionResult, error)
	TranscribeAudio(ctx context.Context, mimeType string, data []byte, languageHint string) (string, error)
	RunAgentTurn(ctx context.Context, input AgentPromptInput) (*AgentLLMOutput, error)
}

// LiveGeminiClient implements AIClient using the official google.golang.org/genai SDK.
type LiveGeminiClient struct {
	client          *genai.Client
	generationModel string
	audioModel      string
	embeddingModel  string
	embeddingDim    int
}

// NewLiveGeminiClient initializes a Gemini API client using GEMINI_API_KEY.
func NewLiveGeminiClient(ctx context.Context, apiKey, genModel, audioModel, embedModel string, embedDim int) (*LiveGeminiClient, error) {
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  apiKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		return nil, fmt.Errorf("create genai client: %w", err)
	}
	return &LiveGeminiClient{
		client:          client,
		generationModel: genModel,
		audioModel:      audioModel,
		embeddingModel:  embedModel,
		embeddingDim:    embedDim,
	}, nil
}

func (g *LiveGeminiClient) ProviderName() string {
	return fmt.Sprintf("gemini-live (%s / %s)", g.generationModel, g.embeddingModel)
}

func (g *LiveGeminiClient) EmbedText(ctx context.Context, text string) ([]float32, error) {
	dim := int32(g.embeddingDim)
	cfg := &genai.EmbedContentConfig{
		OutputDimensionality: &dim,
	}
	contents := []*genai.Content{
		genai.NewContentFromText(text, genai.RoleUser),
	}
	res, err := g.client.Models.EmbedContent(ctx, g.embeddingModel, contents, cfg)
	if err != nil {
		return nil, fmt.Errorf("gemini embed content: %w", err)
	}
	if len(res.Embeddings) == 0 {
		return nil, fmt.Errorf("gemini embed content returned empty embeddings")
	}
	return normalizeVector(res.Embeddings[0].Values), nil
}

func (g *LiveGeminiClient) ExtractDocumentOCR(ctx context.Context, filename, mimeType string, data []byte, docTypeHint string) (*OCRExtractionResult, error) {
	prompt := fmt.Sprintf(`You are an Indian government document OCR and verification engine supporting English, Hindi, and all regional Indian languages.
Analyze the uploaded document (filename: %q, hint: %q).
Return ONLY valid JSON matching this schema:
{
  "detected_doc_type": "aadhaar|pan|bank_passbook|income_certificate|caste_certificate|land_record|ration_card|samagra_id|domicile_certificate|photo|other",
  "image_quality": "good|blurry|partially_cropped|unreadable",
  "quality_reason": "short explanation if not good",
  "issued_at": "YYYY-MM-DD or empty",
  "expires_at": "YYYY-MM-DD or empty",
  "extracted_fields": {
    "full_name": "...",
    "father_or_spouse_name": "...",
    "dob": "YYYY-MM-DD",
    "gender": "Male|Female|Other",
    "masked_id_number": "XXXX-XXXX-1234 (never return full 12 digit Aadhaar)",
    "address": "...",
    "state_code": "2-letter Indian state code e.g. MP, UP, MH",
    "district": "...",
    "pincode": "...",
    "annual_income_inr": 0,
    "caste_category": "General|OBC|SC|ST|EWS",
    "bank_name": "...",
    "account_number": "...",
    "ifsc_code": "...",
    "pan_number": "...",
    "ration_card_number": "...",
    "samagra_id": "...",
    "khasra_number": "...",
    "land_area_hectares": 0.0
  },
  "field_confidences": {"full_name": 0.95}
}
Omit fields that do not apply to this document type.`, filename, docTypeHint)

	parts := []*genai.Part{
		genai.NewPartFromBytes(data, mimeType),
		genai.NewPartFromText(prompt),
	}
	contents := []*genai.Content{
		genai.NewContentFromParts(parts, genai.RoleUser),
	}
	temp := float32(0.1)
	cfg := &genai.GenerateContentConfig{
		Temperature:      &temp,
		ResponseMIMEType: "application/json",
	}

	resp, err := g.client.Models.GenerateContent(ctx, g.generationModel, contents, cfg)
	if err != nil {
		return nil, fmt.Errorf("gemini vision ocr: %w", err)
	}
	var out OCRExtractionResult
	if err := json.Unmarshal([]byte(cleanJSONBlock(resp.Text())), &out); err != nil {
		return nil, fmt.Errorf("unmarshal ocr json: %w", err)
	}
	if out.ExtractedFields == nil {
		out.ExtractedFields = map[string]any{}
	}
	if out.FieldConfidences == nil {
		out.FieldConfidences = map[string]float64{}
	}
	if out.ImageQuality == "" {
		out.ImageQuality = "good"
	}
	return &out, nil
}

func (g *LiveGeminiClient) TranscribeAudio(ctx context.Context, mimeType string, data []byte, languageHint string) (string, error) {
	langSpec := i18n.NormalizeLanguage(languageHint)
	prompt := fmt.Sprintf("Transcribe this Indian citizen's spoken audio accurately in its original spoken language/script (%s / %s, or Hinglish/English). Return ONLY the plain transcript text.", langSpec.NameEn, langSpec.NativeName)
	parts := []*genai.Part{
		genai.NewPartFromBytes(data, mimeType),
		genai.NewPartFromText(prompt),
	}
	contents := []*genai.Content{
		genai.NewContentFromParts(parts, genai.RoleUser),
	}
	resp, err := g.client.Models.GenerateContent(ctx, g.audioModel, contents, nil)
	if err != nil {
		return "", fmt.Errorf("gemini transcribe audio: %w", err)
	}
	return strings.TrimSpace(resp.Text()), nil
}

func (g *LiveGeminiClient) RunAgentTurn(ctx context.Context, input AgentPromptInput) (*AgentLLMOutput, error) {
	langSpec := i18n.NormalizeLanguage(input.Language)
	inputBytes, _ := json.Marshal(input)
	prompt := fmt.Sprintf(`You are JanSahayak, a thoughtful, empathetic multilingual welfare scheme copilot for Indian citizens and CSC operators backed by 2,066+ official schemes from MyScheme.gov.in.
Target reply language: %s (%s / %s).

CRITICAL RULES:
1. Answer the user's SPECIFIC question directly and thoughtfully using the exact details in RetrievedChunks (benefits, rupee amounts, eligibility thresholds, exclusions, step-by-step application process, official portal links, FAQs). NEVER give generic boilerplate!
2. OUT-OF-BOUNDS HANDLING: If the user asks something completely unrelated to Indian government schemes, benefits, eligibility, citizen documents, or welfare applications (e.g. weather, cricket, jokes, coding, general trivia) OR RetrievedChunks are irrelevant to their query, DO NOT force or repeat any previous scheme! Set intent="OUT_OF_SCOPE", target_scheme_slug="", matched_schemes=[], follow_up_questions=[], should_autofill=false, and politely explain in %s what JanSahayak helps with instead.
3. VAULT-FIRST RULE: Check Vault.UploadedDocTypes and Vault.ProfileData FIRST. NEVER ask the user to upload or repeat any document or field already present in the Vault!
4. MISSING DOCS: If any document in the target scheme's required_docs is MISSING from Vault.UploadedDocTypes, clearly tell the citizen in reply_localized which document(s) are missing and offer to upload them right here. List them in matched_schemes[].missing_docs.
5. Only ask up to 3 concise follow-up questions for eligibility criteria NOT already answered in Vault.ProfileData or CollectedAnswers.
6. Write reply_localized and speech_text naturally in %s (%s), plus reply_hi and reply_en.
7. Return ONLY valid JSON matching AgentLLMOutput:
{
  "intent": "DISCOVER|QA_RAG|CHECK_ELIGIBILITY|APPLY_SCHEME|FOLLOWUP_ANSWER|CONFIRM_SUBMIT|OUT_OF_SCOPE",
  "target_scheme_slug": "slug or empty",
  "reply_localized": "Thoughtful, grounded response in %s",
  "reply_hi": "Hindi response",
  "reply_en": "English response",
  "speech_text": "Natural spoken text in %s for TTS",
  "extracted_answers": {"field_key": true},
  "matched_schemes": [
    {
      "slug": "...",
      "name_en": "...",
      "name_hi": "...",
      "verdict": "ELIGIBLE|CONDITIONALLY_ELIGIBLE|INELIGIBLE|NEEDS_INFO",
      "benefit_summary_en": "...",
      "benefit_summary_hi": "...",
      "satisfied_docs_from_vault": ["aadhaar"],
      "missing_docs": ["ration_card"],
      "citations": [{"chunk_id": "...", "scheme_slug": "...", "section": "...", "snippet": "...", "similarity": 0.9}]
    }
  ],
  "follow_up_questions": [
    {"field_key": "...", "question_hi": "...", "question_en": "...", "question_localized": "...", "answer_type": "boolean|string|number"}
  ],
  "should_autofill": false,
  "should_submit": false
}

CONTEXT JSON:
%s`, langSpec.NameEn, langSpec.NativeName, langSpec.Code,
		langSpec.NameEn, langSpec.NameEn, langSpec.NativeName, langSpec.NameEn, langSpec.NameEn, string(inputBytes))

	temp := float32(0.25)
	cfg := &genai.GenerateContentConfig{
		Temperature:      &temp,
		ResponseMIMEType: "application/json",
	}
	contents := []*genai.Content{
		genai.NewContentFromText(prompt, genai.RoleUser),
	}
	resp, err := g.client.Models.GenerateContent(ctx, g.generationModel, contents, cfg)
	if err != nil {
		return nil, fmt.Errorf("gemini agent turn: %w", err)
	}
	var out AgentLLMOutput
	if err := json.Unmarshal([]byte(cleanJSONBlock(resp.Text())), &out); err != nil {
		return nil, fmt.Errorf("unmarshal agent json: %w", err)
	}
	if out.ReplyLocalized == "" {
		if langSpec.Code == "en-IN" {
			out.ReplyLocalized = out.ReplyEn
		} else {
			out.ReplyLocalized = out.ReplyHi
		}
	}
	return &out, nil
}

// ============================================================================
// DemoFallbackClient — Local OCR + Extractive Thoughtful RAG Synthesizer
// ============================================================================

// DemoFallbackClient provides deterministic embeddings, local OCR extraction, and
// chunk-grounded extractive RAG synthesis when GEMINI_API_KEY is not configured.
type DemoFallbackClient struct {
	embeddingDim int
}

// NewDemoFallbackClient builds a local demo AI client with the configured embedding width.
func NewDemoFallbackClient(embeddingDim int) *DemoFallbackClient {
	if embeddingDim <= 0 {
		embeddingDim = 1536
	}
	return &DemoFallbackClient{embeddingDim: embeddingDim}
}

func (d *DemoFallbackClient) ProviderName() string {
	return "local-hybrid-rag (myscheme-2066 + extractive-synthesis)"
}

func (d *DemoFallbackClient) EmbedText(_ context.Context, text string) ([]float32, error) {
	vec := make([]float32, d.embeddingDim)
	expanded := expandBilingualConcepts(text)
	tokens := tokenize(expanded)

	for _, tok := range tokens {
		addHashedFeature(vec, tok, 1.0)
		runes := []rune(tok)
		for i := 0; i+3 <= len(runes); i++ {
			addHashedFeature(vec, string(runes[i:i+3]), 0.35)
		}
	}
	return normalizeVector(vec), nil
}

func (d *DemoFallbackClient) ExtractDocumentOCR(ctx context.Context, filename, mimeType string, data []byte, docTypeHint string) (*OCRExtractionResult, error) {
	rawOCRText := ocr.ExtractTextLocal(ctx, filename, mimeType, data)
	parsedType, parsedFields, parsedConf := ocr.ParseOCRTextFields(rawOCRText, filename, docTypeHint)

	lowName := strings.ToLower(filename + " " + docTypeHint)
	docType := parsedType
	if docType == "other" || docType == "" {
		switch {
		case strings.Contains(lowName, "samagra"):
			docType = "samagra_id"
		case strings.Contains(lowName, "caste") || strings.Contains(lowName, "jati"):
			docType = "caste_certificate"
		case strings.Contains(lowName, "ration"):
			docType = "ration_card"
		case strings.Contains(lowName, "aadhaar") || strings.Contains(lowName, "adhar"):
			docType = "aadhaar"
		case strings.Contains(lowName, "bank") || strings.Contains(lowName, "passbook"):
			docType = "bank_passbook"
		case strings.Contains(lowName, "income"):
			docType = "income_certificate"
		case strings.Contains(lowName, "land") || strings.Contains(lowName, "khatauni"):
			docType = "land_record"
		case strings.Contains(lowName, "pan"):
			docType = "pan"
		case strings.Contains(lowName, "domicile") || strings.Contains(lowName, "niwas"):
			docType = "domicile_certificate"
		default:
			docType = "other"
		}
	}

	quality := "good"
	qualityReason := ""
	if strings.Contains(lowName, "blur") {
		quality = "blurry"
		qualityReason = "Document scan appears blurry; key numbers may be hard to read."
	}

	fields, confidences, issuedAt, expiresAt := defaultFieldsForDocType(docType, lowName)
	for k, v := range parsedFields {
		fields[k] = v
	}
	for k, c := range parsedConf {
		confidences[k] = c
	}

	extractInlineTestOverrides(rawOCRText, fields, &issuedAt, &expiresAt)
	if len(rawOCRText) == 0 && len(data) < 2048 && isMostlyPrintableText(string(data)) {
		extractInlineTestOverrides(string(data), fields, &issuedAt, &expiresAt)
	}

	return &OCRExtractionResult{
		DetectedDocType:  docType,
		ImageQuality:     quality,
		QualityReason:    qualityReason,
		IssuedAt:         issuedAt,
		ExpiresAt:        expiresAt,
		ExtractedFields:  fields,
		FieldConfidences: confidences,
	}, nil
}

func defaultFieldsForDocType(docType, lowName string) (map[string]any, map[string]float64, string, string) {
	fields := map[string]any{}
	confidences := map[string]float64{}
	var issuedAt, expiresAt string

	switch docType {
	case "aadhaar":
		fields = map[string]any{
			"full_name":        "Ramesh Patel",
			"dob":              "1980-05-14",
			"gender":           "Male",
			"masked_id_number": "XXXX-XXXX-4821",
			"address":          "Gram Nipaniya, Tehsil Ichhawar, District Sehore, MP",
			"state_code":       "MP",
			"district":         "Sehore",
			"pincode":          "466115",
		}
		confidences = map[string]float64{"full_name": 0.98, "dob": 0.97, "masked_id_number": 0.99}
	case "bank_passbook":
		name := "Ramesh Patel"
		if strings.Contains(lowName, "mismatch") || strings.Contains(lowName, "verma") {
			name = "Sunita Verma"
		}
		fields = map[string]any{
			"full_name":      name,
			"bank_name":      "State Bank of India",
			"account_number": "30981234567",
			"ifsc_code":      "SBIN0004321",
		}
		confidences = map[string]float64{"full_name": 0.95, "account_number": 0.96, "ifsc_code": 0.97}
	case "income_certificate":
		income := 72000
		issuedAt = "2026-03-10"
		expiresAt = "2027-03-09"
		if strings.Contains(lowName, "expired") || strings.Contains(lowName, "old") {
			issuedAt = "2024-02-01"
			expiresAt = "2025-01-31"
		}
		if strings.Contains(lowName, "high_income") {
			income = 340000
		}
		fields = map[string]any{
			"full_name":         "Ramesh Patel",
			"annual_income_inr": income,
			"state_code":        "MP",
			"district":          "Sehore",
		}
		confidences = map[string]float64{"full_name": 0.94, "annual_income_inr": 0.93}
	case "land_record":
		fields = map[string]any{
			"full_name":          "Ramesh Patel",
			"khasra_number":      "142/2",
			"land_area_hectares": 1.4,
			"state_code":         "MP",
			"district":           "Sehore",
		}
		confidences = map[string]float64{"full_name": 0.93, "khasra_number": 0.92, "land_area_hectares": 0.91}
	case "caste_certificate":
		fields = map[string]any{
			"full_name":      "Ramesh Patel",
			"caste_category": "OBC",
			"state_code":     "MP",
		}
		issuedAt = "2025-07-01"
		confidences = map[string]float64{"full_name": 0.95, "caste_category": 0.96}
	case "ration_card":
		fields = map[string]any{
			"full_name":           "Ramesh Patel",
			"ration_card_number":  "MP-SEH-882104",
			"family_member_count": 4,
		}
		confidences = map[string]float64{"ration_card_number": 0.94}
	case "samagra_id":
		fields = map[string]any{
			"full_name":  "Ramesh Patel",
			"samagra_id": "104829315",
			"state_code": "MP",
		}
		confidences = map[string]float64{"samagra_id": 0.95}
	case "pan":
		fields = map[string]any{
			"full_name":  "Ramesh Patel",
			"pan_number": "ABCDE1234F",
		}
		confidences = map[string]float64{"pan_number": 0.97}
	default:
		fields = map[string]any{
			"full_name":  "Ramesh Patel",
			"state_code": "MP",
			"district":   "Sehore",
		}
		confidences = map[string]float64{"full_name": 0.90}
	}
	return fields, confidences, issuedAt, expiresAt
}

func (d *DemoFallbackClient) TranscribeAudio(_ context.Context, _ string, data []byte, languageHint string) (string, error) {
	raw := strings.TrimSpace(string(data))
	if len(raw) > 0 && len(raw) < 400 && isMostlyPrintableText(raw) {
		return raw, nil
	}
	return i18n.NormalizeLanguage(languageHint).SamplePrompt, nil
}

func (d *DemoFallbackClient) RunAgentTurn(_ context.Context, input AgentPromptInput) (*AgentLLMOutput, error) {
	langSpec := i18n.NormalizeLanguage(input.Language)
	low := strings.ToLower(strings.TrimSpace(input.Transcript))
	extracted := map[string]any{}
	for k, v := range input.ExplicitAnswers {
		extracted[k] = v
	}

	// 1. Confirmation to submit active draft.
	if (strings.Contains(low, "submit") || strings.Contains(low, "सबमिट") || strings.Contains(low, "jama") || strings.Contains(low, "confirm")) &&
		!strings.Contains(low, "apply") && !strings.Contains(low, "अप्लाई") && !strings.Contains(low, "upload") {
		replyHi := "बढ़िया! आपका आवेदन सभी सत्यापित दस्तावेज़ों के साथ सबमिट किया जा रहा है।"
		replyEn := "Great! Submitting your pre-filled application packet now."
		replyLoc := i18n.LocalizeGeneralReply(langSpec.Code, replyHi, replyEn)
		return &AgentLLMOutput{
			Intent:           "CONFIRM_SUBMIT",
			TargetSchemeSlug: input.ActiveSchemeSlug,
			ReplyLocalized:   replyLoc,
			ReplyHi:          replyHi,
			ReplyEn:          replyEn,
			SpeechText:       replyLoc,
			ExtractedAnswers: extracted,
			ShouldAutofill:   true,
			ShouldSubmit:     true,
		}, nil
	}

	// 2. Out-of-bounds detection! Never hijack unrelated questions into a previous scheme.
	if !input.IsContinuation && isOutOfBoundsQuery(input.Transcript, input.RetrievedChunks) {
		return buildOutOfScopeOutput(langSpec.Code, input.Transcript), nil
	}

	// 3. Determine intent cleanly: Apply vs Discovery vs Specific RAG Q&A.
	isApplyIntent := strings.Contains(low, "apply") || strings.Contains(low, "bhar") || strings.Contains(low, "form") ||
		strings.Contains(low, "uploaded") || strings.Contains(low, "upload") ||
		strings.Contains(input.Transcript, "अप्लाई") || strings.Contains(input.Transcript, "आवेदन") ||
		strings.Contains(input.Transcript, "भर") || strings.Contains(input.Transcript, "अपलोड") ||
		strings.Contains(input.Transcript, "अर्ज") || strings.Contains(input.Transcript, "আবেদন") ||
		strings.Contains(input.Transcript, "விண்ணப்பிக்க") || strings.Contains(input.Transcript, "దరఖాస్తు") ||
		strings.Contains(input.Transcript, "અરજી") || strings.Contains(input.Transcript, "ಅರ್ಜಿ") ||
		strings.Contains(input.Transcript, "ਅਪਲਾਈ") || strings.Contains(input.Transcript, "അപേക്ഷിക്കണം") ||
		strings.Contains(input.Transcript, "ଆବେଦନ")

	isDiscovery := !isApplyIntent && (strings.Contains(low, "kaun") || strings.Contains(low, "which") ||
		strings.Contains(low, "eligible") || strings.Contains(low, "schemes for") ||
		strings.Contains(low, "yojana hai") || strings.Contains(input.Transcript, "कौन") || strings.Contains(input.Transcript, "पात्र"))

	isQuestion := !isApplyIntent && !isDiscovery && (strings.Contains(low, "?") ||
		strings.Contains(low, "what") || strings.Contains(low, "how") || strings.Contains(low, "who") ||
		strings.Contains(low, "why") || strings.Contains(low, "explain") || strings.Contains(low, "tell me") ||
		strings.Contains(low, "details") || strings.Contains(low, "exclusion") || strings.Contains(low, "benefit") ||
		strings.Contains(low, "document") || strings.Contains(low, "kya") || strings.Contains(low, "kaise") ||
		strings.Contains(low, "kitna") || strings.Contains(input.Transcript, "क्या") || strings.Contains(input.Transcript, "कैसे") ||
		strings.Contains(input.Transcript, "कितना") || strings.Contains(input.Transcript, "कौन"))

	if isDiscovery {
		return buildDiscoveryOutput(langSpec.Code, input, extracted), nil
	}

	targetSlug := ""
	if input.ActiveSchemeSlug != "" {
		targetSlug = input.ActiveSchemeSlug
	} else if len(input.RetrievedChunks) > 0 {
		targetSlug = input.RetrievedChunks[0].SchemeSlug
	}
	if targetSlug == "" {
		return buildOutOfScopeOutput(langSpec.Code, input.Transcript), nil
	}

	if input.IsContinuation || isApplyIntent {
		parseAnswersFromUtterance(targetSlug, input.Transcript, input.CollectedAnswers, extracted)
	}

	scheme := findScheme(input.CandidateSchemes, targetSlug)
	if scheme == nil && len(input.CandidateSchemes) > 0 {
		scheme = &input.CandidateSchemes[0]
		targetSlug = scheme.Slug
	}

	// Thoughtful Informational RAG Q&A path (answers specific questions directly from retrieved chunks!).
	if isQuestion && !input.IsContinuation {
		return buildThoughtfulQAOutput(langSpec.Code, input, scheme, targetSlug, extracted), nil
	}

	vaultSet := makeSet(input.Vault.UploadedDocTypes)
	var satisfied, missing []string
	if scheme != nil {
		for _, req := range scheme.RequiredDocs {
			if vaultSet[req] {
				satisfied = append(satisfied, req)
			} else {
				missing = append(missing, req)
			}
		}
	}

	mergedFacts := mergeFactMaps(input.Vault.ProfileData, input.CollectedAnswers, extracted)
	followUps := missingFollowUpQuestions(langSpec.Code, targetSlug, mergedFacts)
	if len(followUps) > 4 {
		followUps = followUps[:4]
	}

	citations := collectCitations(input.RetrievedChunks, targetSlug, 3)

	verdict := "ELIGIBLE"
	if len(missing) > 0 {
		verdict = "CONDITIONALLY_ELIGIBLE"
	}
	if len(followUps) > 0 {
		verdict = "NEEDS_INFO"
	}
	if reasons := checkDeterministicExclusion(scheme, mergedFacts); reasons != "" {
		verdict = "INELIGIBLE"
	}

	schemeNameHi, schemeNameEn, benefitHi, benefitEn := targetSlug, targetSlug, "", ""
	if scheme != nil {
		schemeNameHi = scheme.NameHi
		schemeNameEn = scheme.NameEn
		benefitHi = scheme.BenefitSummaryHi
		benefitEn = scheme.BenefitSummaryEn
	}

	matched := []models.MatchedSchemeResult{
		{
			Slug:                   targetSlug,
			NameEn:                 schemeNameEn,
			NameHi:                 schemeNameHi,
			Verdict:                verdict,
			BenefitSummaryEn:       benefitEn,
			BenefitSummaryHi:       benefitHi,
			SatisfiedDocsFromVault: satisfied,
			MissingDocs:            missing,
			Citations:              citations,
		},
	}

	extractedContext := synthesizeChunkFacts(input.Transcript, input.RetrievedChunks, targetSlug, 2)
	replyHi, replyEn, replyLoc := buildSchemeReply(langSpec.Code, input.Vault.FullName, schemeNameHi, schemeNameEn, benefitHi, benefitEn, extractedContext, satisfied, missing, followUps, verdict)

	intent := "CHECK_ELIGIBILITY"
	shouldAutofill := false
	if isApplyIntent || input.ActiveSchemeSlug != "" || len(extracted) > 0 {
		intent = "APPLY_SCHEME"
		if len(followUps) == 0 {
			shouldAutofill = true
		}
	}

	return &AgentLLMOutput{
		Intent:            intent,
		TargetSchemeSlug:  targetSlug,
		ReplyLocalized:    replyLoc,
		ReplyHi:           replyHi,
		ReplyEn:           replyEn,
		SpeechText:        replyLoc,
		ExtractedAnswers:  extracted,
		MatchedSchemes:    matched,
		FollowUpQuestions: followUps,
		ShouldAutofill:    shouldAutofill,
		ShouldSubmit:      false,
	}, nil
}

func isOutOfBoundsQuery(transcript string, chunks []models.SchemeChunk) bool {
	low := strings.ToLower(strings.TrimSpace(transcript))
	nonWelfareSignals := []string{
		"weather", "temperature", "rain", "cricket", "football", "ipl", "score",
		"movie", "song", "joke", "poem", "story", "python", "javascript", "java code",
		"capital of", "prime minister of", "president of", "who won", "stock price",
		"bitcoin", "crypto", "recipe", "cook", "biryani", "math", "solve ", "translate ",
	}
	welfareSignals := []string{
		"scheme", "yojana", "योजना", "pension", "पेंशन", "scholarship", "छात्रवृत्ति",
		"kisan", "किसान", "ayushman", "आयुष्मान", "ladli", "लाड़ली", "mudra", "मुद्रा",
		"awas", "आवास", "subsidy", "loan", "लोन", "benefit", "eligible", "eligibility",
		"document", "aadhaar", "ration", "samagra", "caste", "income", "apply", "अप्लाई",
		"farmer", "woman", "widow", "disability", "divyang", "fish", "solar", "msme",
	}

	hasWelfare := false
	for _, w := range welfareSignals {
		if strings.Contains(low, w) || strings.Contains(transcript, w) {
			hasWelfare = true
			break
		}
	}
	if !hasWelfare {
		for _, nw := range nonWelfareSignals {
			if strings.Contains(low, nw) {
				return true
			}
		}
	}

	if len(chunks) == 0 {
		return true
	}
	return chunks[0].Similarity < 0.28 && !hasWelfare
}

func buildOutOfScopeOutput(langCode, transcript string) *AgentLLMOutput {
	en := fmt.Sprintf("I noticed you asked: \"%s\". That falls outside Indian government welfare schemes, eligibility rules, and application assistance. I am grounded in 2,066+ official schemes from MyScheme.gov.in — try asking me about farmer support, student scholarships, women's welfare, MSME loans, pensions, or say \"Which schemes am I eligible for?\"", transcript)
	hi := fmt.Sprintf("आपने \"%s\" के बारे में पूछा, जो सरकारी योजनाओं और आवेदन सहायता के दायरे से बाहर है। मैं MyScheme.gov.in की 2,066+ केंद्रीय और राज्य योजनाओं, पात्रता, दस्तावेज़ और फॉर्म ऑटो-फ़िल में मदद करता हूँ — जैसे किसान सहायता, छात्रवृत्ति, महिला योजना, आवास, या पेंशन के बारे में पूछें।", transcript)
	loc := i18n.LocalizeGeneralReply(langCode, hi, en)
	return &AgentLLMOutput{
		Intent:           "OUT_OF_SCOPE",
		TargetSchemeSlug: "",
		ReplyLocalized:   loc,
		ReplyHi:          hi,
		ReplyEn:          en,
		SpeechText:       loc,
		MatchedSchemes:   []models.MatchedSchemeResult{},
	}
}

func buildThoughtfulQAOutput(langCode string, input AgentPromptInput, scheme *models.Scheme, targetSlug string, extracted map[string]any) *AgentLLMOutput {
	vaultSet := makeSet(input.Vault.UploadedDocTypes)
	var satisfied, missing []string
	nameEn, nameHi, benefitEn, benefitHi := targetSlug, targetSlug, "", ""
	officialLink, appMode := "", ""
	if scheme != nil {
		nameEn = scheme.NameEn
		nameHi = scheme.NameHi
		benefitEn = scheme.BenefitSummaryEn
		benefitHi = scheme.BenefitSummaryHi
		officialLink = scheme.SourceURL
		if m, ok := scheme.EligibilityRules["application_mode"].(string); ok {
			appMode = m
		}
		for _, req := range scheme.RequiredDocs {
			if vaultSet[req] {
				satisfied = append(satisfied, req)
			} else {
				missing = append(missing, req)
			}
		}
	}

	facts := synthesizeChunkFacts(input.Transcript, input.RetrievedChunks, targetSlug, 3)
	if facts == "" {
		facts = benefitEn
	}

	metaBits := []string{}
	if appMode != "" {
		metaBits = append(metaBits, "Mode: "+appMode)
	}
	if officialLink != "" {
		metaBits = append(metaBits, "Portal: "+officialLink)
	}
	metaLine := ""
	if len(metaBits) > 0 {
		metaLine = " (" + strings.Join(metaBits, " | ") + ")"
	}

	vaultNoteEn := ""
	vaultNoteHi := ""
	if len(satisfied) > 0 {
		vaultNoteEn = fmt.Sprintf(" From your Vault, you already have [%s].", strings.Join(satisfied, ", "))
		vaultNoteHi = fmt.Sprintf(" आपके वॉल्ट में [%s] पहले से मौजूद हैं।", strings.Join(satisfied, ", "))
	}
	if len(missing) > 0 {
		vaultNoteEn += fmt.Sprintf(" Missing doc(s) if you decide to apply: %s.", strings.Join(missing, ", "))
		vaultNoteHi += fmt.Sprintf(" आवेदन करने पर ज़रूरी लापता दस्तावेज़: %s।", strings.Join(missing, ", "))
	}

	en := fmt.Sprintf("According to official MyScheme guidelines for %s%s:\n%s%s\n\nSay \"Apply for %s\" whenever you want me to auto-fill the form from your Vault.", nameEn, metaLine, facts, vaultNoteEn, nameEn)
	hi := fmt.Sprintf("%s के आधिकारिक MyScheme दिशानिर्देशों के अनुसार%s:\n%s%s\n\nयदि आप आवेदन करना चाहते हैं तो बोलें: \"%s के लिए अप्लाई कर दो\"।", nameHi, metaLine, facts, vaultNoteHi, nameHi)
	loc := i18n.LocalizeGeneralReply(langCode, hi, en)

	verdict := "ELIGIBLE"
	if len(missing) > 0 {
		verdict = "CONDITIONALLY_ELIGIBLE"
	}

	return &AgentLLMOutput{
		Intent:           "QA_RAG",
		TargetSchemeSlug: targetSlug,
		ReplyLocalized:   loc,
		ReplyHi:          hi,
		ReplyEn:          en,
		SpeechText:       loc,
		ExtractedAnswers: extracted,
		MatchedSchemes: []models.MatchedSchemeResult{
			{
				Slug:                   targetSlug,
				NameEn:                 nameEn,
				NameHi:                 nameHi,
				Verdict:                verdict,
				BenefitSummaryEn:       benefitEn,
				BenefitSummaryHi:       benefitHi,
				SatisfiedDocsFromVault: satisfied,
				MissingDocs:            missing,
				Citations:              collectCitations(input.RetrievedChunks, targetSlug, 3),
			},
		},
	}
}

func buildDiscoveryOutput(langCode string, input AgentPromptInput, extracted map[string]any) *AgentLLMOutput {
	vaultSet := makeSet(input.Vault.UploadedDocTypes)
	var matched []models.MatchedSchemeResult
	var summaryLines []string

	// Prefer schemes matched by RAG chunks first across all 2,066 schemes!
	for _, sc := range input.CandidateSchemes {
		if sc.StateCode != "ALL" && input.Vault.StateCode != "" && input.Vault.StateCode != "ALL" && sc.StateCode != input.Vault.StateCode {
			continue
		}
		if reason := checkDeterministicExclusion(&sc, input.Vault.ProfileData); reason != "" {
			continue
		}
		var sat, miss []string
		for _, req := range sc.RequiredDocs {
			if vaultSet[req] {
				sat = append(sat, req)
			} else {
				miss = append(miss, req)
			}
		}
		verdict := "CONDITIONALLY_ELIGIBLE"
		if len(miss) == 0 {
			verdict = "ELIGIBLE"
		}
		matched = append(matched, models.MatchedSchemeResult{
			Slug:                   sc.Slug,
			NameEn:                 sc.NameEn,
			NameHi:                 sc.NameHi,
			Verdict:                verdict,
			BenefitSummaryEn:       sc.BenefitSummaryEn,
			BenefitSummaryHi:       sc.BenefitSummaryHi,
			SatisfiedDocsFromVault: sat,
			MissingDocs:            miss,
			Citations:              collectCitations(input.RetrievedChunks, sc.Slug, 2),
		})
		summaryLines = append(summaryLines, fmt.Sprintf("• %s: %s", sc.NameEn, sc.BenefitSummaryEn))
		if len(matched) >= 4 {
			break
		}
	}

	listStr := strings.Join(summaryLines, "\n")
	replyEn := fmt.Sprintf("Hi %s! Searching across 2,066+ MyScheme programs alongside your Vault documents (%s), here are your strongest matches:\n%s\n\nAsk about any scheme's exclusions/benefits or say \"Apply for <scheme name>\".",
		input.Vault.FullName, strings.Join(input.Vault.UploadedDocTypes, ", "), listStr)
	replyHi := fmt.Sprintf("नमस्ते %s जी! 2,066+ MyScheme योजनाओं और आपके वॉल्ट दस्तावेज़ों (%s) के आधार पर सबसे उपयुक्त योजनाएं:\n%s\n\nकिसी भी योजना के बारे में विस्तार से पूछें या \"Apply for <योजना>\" बोलें।",
		input.Vault.FullName, strings.Join(input.Vault.UploadedDocTypes, ", "), listStr)
	replyLoc := i18n.LocalizeGeneralReply(langCode, replyHi, replyEn)

	return &AgentLLMOutput{
		Intent:           "DISCOVER",
		ReplyLocalized:   replyLoc,
		ReplyHi:          replyHi,
		ReplyEn:          replyEn,
		SpeechText:       replyLoc,
		ExtractedAnswers: extracted,
		MatchedSchemes:   matched,
	}
}

func buildSchemeReply(langCode, citizenName, nameHi, nameEn, benefitHi, benefitEn, chunkFacts string, satisfied, missing []string, followUps []models.FollowUpQuestion, verdict string) (string, string, string) {
	satText := "कोई नहीं"
	satTextEn := "none"
	if len(satisfied) > 0 {
		satText = strings.Join(satisfied, ", ")
		satTextEn = satText
	}

	if verdict == "INELIGIBLE" {
		hi := fmt.Sprintf("%s जी, %s के आधिकारिक नियमों के अनुसार आपकी वर्तमान प्रोफ़ाइल पात्रता मानदंड से बाहर है। (%s)", citizenName, nameHi, chunkFacts)
		en := fmt.Sprintf("%s, based on official %s eligibility rules, your current profile does not meet the criteria. (%s)", citizenName, nameEn, chunkFacts)
		return hi, en, i18n.LocalizeGeneralReply(langCode, hi, en)
	}

	if len(missing) > 0 && len(followUps) == 0 {
		hi := i18n.LocalizeMissingDocsMessage("hi-IN", citizenName, nameHi, satisfied, missing)
		en := i18n.LocalizeMissingDocsMessage("en-IN", citizenName, nameEn, satisfied, missing)
		if chunkFacts != "" {
			en += "\n\nKey Scheme Details: " + chunkFacts
			hi += "\n\nमुख्य जानकारी: " + chunkFacts
		}
		loc := i18n.LocalizeMissingDocsMessage(langCode, citizenName, nameEn, satisfied, missing)
		if langCode == "hi-IN" {
			loc = hi
		}
		return hi, en, loc
	}

	if len(followUps) > 0 {
		qHi := followUps[0].QuestionHi
		qEn := followUps[0].QuestionEn
		replyHi := fmt.Sprintf("जी %s जी, %s (%s) के लिए आपके वॉल्ट में [%s] पहले से मौजूद हैं — इन्हें दोबारा अपलोड करने की ज़रूरत नहीं है।\n%s\nफॉर्म पूरा करने के लिए बस %d छोटा सवाल: %s",
			citizenName, nameHi, benefitHi, satText, chunkFacts, len(followUps), qHi)
		replyEn := fmt.Sprintf("Hi %s, your Document Vault already has [%s] for %s (%s) — no need to re-upload them.\n%s\nJust %d quick question(s) left: %s",
			citizenName, satTextEn, nameEn, benefitEn, chunkFacts, len(followUps), qEn)
		if len(missing) > 0 {
			replyHi += fmt.Sprintf(" (नोट: %s दस्तावेज़ अभी वॉल्ट में नहीं है — नीचे से सीधे अपलोड करें।)", strings.Join(missing, ", "))
			replyEn += fmt.Sprintf(" (Note: required document(s) [%s] not yet in Vault — upload directly below.)", strings.Join(missing, ", "))
		}
		return replyHi, replyEn, i18n.LocalizeGeneralReply(langCode, replyHi, replyEn)
	}

	replyHi := fmt.Sprintf("शानदार %s जी! %s (%s) के लिए आपके वॉल्ट दस्तावेज़ [%s] और सभी पात्रता विवरण पूरे हो चुके हैं। मैंने आपका फॉर्म ऑटो-फ़िल कर दिया है — नीचे प्रीव्यू जांचकर सबमिट करें।",
		citizenName, nameHi, benefitHi, satText)
	replyEn := fmt.Sprintf("All set, %s! Your vault documents [%s] and answers for %s (%s) are complete. I have auto-filled your application draft below — review and submit.",
		citizenName, satTextEn, nameEn, benefitEn)
	return replyHi, replyEn, i18n.LocalizeGeneralReply(langCode, replyHi, replyEn)
}

// synthesizeChunkFacts ranks and extracts the most relevant sentences directly from retrieved RAG chunks.
func synthesizeChunkFacts(query string, chunks []models.SchemeChunk, targetSlug string, maxSentences int) string {
	lowQ := strings.ToLower(query)
	qTokens := tokenize(expandBilingualConcepts(query))

	desiredSection := ""
	switch {
	case strings.Contains(lowQ, "exclu") || strings.Contains(lowQ, "not eligible") || strings.Contains(lowQ, "ineligib") || strings.Contains(query, "अपात्र"):
		desiredSection = "exclu"
	case strings.Contains(lowQ, "doc") || strings.Contains(query, "दस्तावेज़"):
		desiredSection = "document"
	case strings.Contains(lowQ, "process") || strings.Contains(lowQ, "how to apply") || strings.Contains(query, "कैसे"):
		desiredSection = "process"
	case strings.Contains(lowQ, "benefit") || strings.Contains(lowQ, "amount") || strings.Contains(lowQ, "how much") || strings.Contains(query, "लाभ") || strings.Contains(query, "कितना"):
		desiredSection = "benefit"
	case strings.Contains(lowQ, "eligib") || strings.Contains(query, "पात्र"):
		desiredSection = "eligib"
	}

	type scoredSent struct {
		text  string
		score float64
	}
	var candidates []scoredSent
	seen := make(map[string]bool)

	for _, ch := range chunks {
		if targetSlug != "" && ch.SchemeSlug != targetSlug {
			continue
		}
		body := ch.Content
		if idx := strings.Index(body, "]\n"); idx >= 0 {
			body = body[idx+2:]
		}
		secLow := strings.ToLower(ch.SectionTitle)
		secBonus := 0.0
		if desiredSection != "" && strings.Contains(secLow, desiredSection) {
			secBonus = 2.5
		}

		rawParts := regexp.MustCompile(`[\n•]|(?:\.\s+)`).Split(body, -1)
		for _, s := range rawParts {
			trimmed := strings.TrimSpace(strings.TrimPrefix(s, "- "))
			if len(trimmed) < 25 || len(trimmed) > 340 {
				continue
			}
			if seen[trimmed] {
				continue
			}
			seen[trimmed] = true

			lowS := strings.ToLower(trimmed)
			sc := secBonus + ch.Similarity
			for _, qt := range qTokens {
				if len(qt) > 2 && strings.Contains(lowS, qt) {
					sc += 1.0
				}
			}
			candidates = append(candidates, scoredSent{text: trimmed, score: sc})
		}
	}

	sort.Slice(candidates, func(i, j int) bool { return candidates[i].score > candidates[j].score })
	if len(candidates) > maxSentences {
		candidates = candidates[:maxSentences]
	}
	lines := make([]string, 0, len(candidates))
	for _, c := range candidates {
		lines = append(lines, "• "+c.text)
	}
	return strings.Join(lines, "\n")
}

func missingFollowUpQuestions(langCode, slug string, facts map[string]any) []models.FollowUpQuestion {
	var qs []models.FollowUpQuestion
	has := func(k string) bool {
		v, ok := facts[k]
		return ok && v != nil && fmt.Sprintf("%v", v) != ""
	}
	localizeQ := func(qHi, qEn string) string {
		if i18n.NormalizeLanguage(langCode).Code == "hi-IN" {
			return qHi
		}
		return qEn
	}

	switch slug {
	case "pm-kisan":
		if !has("family_govt_employee_or_taxpayer") {
			qHi := "क्या आपके परिवार में कोई सरकारी नौकरी (ग्रुप D छोड़कर) में है या इनकम टैक्स भरता है?"
			qEn := "Is anyone in your family a government employee (excluding Group D) or an income tax payer?"
			qs = append(qs, models.FollowUpQuestion{
				FieldKey: "family_govt_employee_or_taxpayer", QuestionHi: qHi, QuestionEn: qEn,
				QuestionLocalized: localizeQ(qHi, qEn), AnswerType: "boolean",
			})
		}
	case "ladli-behna":
		if !has("marital_status") {
			qHi := "आपकी वैवाहिक स्थिति क्या है (विवाहित / विधवा / तलाकशुदा)?"
			qEn := "What is your marital status (Married / Widowed / Divorced)?"
			qs = append(qs, models.FollowUpQuestion{
				FieldKey: "marital_status", QuestionHi: qHi, QuestionEn: qEn,
				QuestionLocalized: localizeQ(qHi, qEn), AnswerType: "string",
			})
		}
		if !has("owns_four_wheeler_or_excess_land") {
			qHi := "क्या आपके परिवार के पास चार पहिया वाहन (ट्रैक्टर छोड़कर) या 5 एकड़ से अधिक भूमि है?"
			qEn := "Does your family own a four-wheeler (excluding tractor) or more than 5 acres of land?"
			qs = append(qs, models.FollowUpQuestion{
				FieldKey: "owns_four_wheeler_or_excess_land", QuestionHi: qHi, QuestionEn: qEn,
				QuestionLocalized: localizeQ(qHi, qEn), AnswerType: "boolean",
			})
		}
	case "ayushman-bharat":
		if !has("family_member_count") {
			qHi := "आयुष्मान कार्ड में परिवार के कितने सदस्य जोड़ने हैं?"
			qEn := "How many family members should be linked on the Ayushman card?"
			qs = append(qs, models.FollowUpQuestion{
				FieldKey: "family_member_count", QuestionHi: qHi, QuestionEn: qEn,
				QuestionLocalized: localizeQ(qHi, qEn), AnswerType: "number",
			})
		}
	case "pm-mudra":
		if !has("business_activity") {
			qHi := "आप किस व्यापार (जैसे सिलाई, किराना दुकान, हस्तशिल्प) के लिए ऋण चाहते हैं?"
			qEn := "What business activity (e.g., tailoring, retail shop, artisan work) is the loan for?"
			qs = append(qs, models.FollowUpQuestion{
				FieldKey: "business_activity", QuestionHi: qHi, QuestionEn: qEn,
				QuestionLocalized: localizeQ(qHi, qEn), AnswerType: "string",
			})
		}
		if !has("requested_loan_amount_inr") {
			qHi := "आपको कितने रुपये का मुद्रा लोन चाहिए?"
			qEn := "How much Mudra loan amount (in INR) do you need?"
			qs = append(qs, models.FollowUpQuestion{
				FieldKey: "requested_loan_amount_inr", QuestionHi: qHi, QuestionEn: qEn,
				QuestionLocalized: localizeQ(qHi, qEn), AnswerType: "number",
			})
		}
		if !has("has_existing_loan_default") {
			qHi := "क्या आपका किसी बैंक में कोई पुराना लोन डिफ़ॉल्ट है?"
			qEn := "Do you have any previous defaulted bank loan?"
			qs = append(qs, models.FollowUpQuestion{
				FieldKey: "has_existing_loan_default", QuestionHi: qHi, QuestionEn: qEn,
				QuestionLocalized: localizeQ(qHi, qEn), AnswerType: "boolean",
			})
		}
	case "pm-awas-gramin":
		if !has("current_housing_kutcha_or_houseless") {
			qHi := "क्या आप वर्तमान में कच्चे मकान में रहते हैं या बेघर हैं?"
			qEn := "Do you currently live in a kutcha house or are houseless?"
			qs = append(qs, models.FollowUpQuestion{
				FieldKey: "current_housing_kutcha_or_houseless", QuestionHi: qHi, QuestionEn: qEn,
				QuestionLocalized: localizeQ(qHi, qEn), AnswerType: "boolean",
			})
		}
	}
	return qs
}

func parseAnswersFromUtterance(slug, transcript string, existing, out map[string]any) {
	low := strings.ToLower(transcript)
	isNo := strings.Contains(low, "nahi") || strings.Contains(low, "nahin") || strings.Contains(low, "no ") ||
		low == "no" || strings.Contains(transcript, "नहीं") || strings.Contains(transcript, "ना")
	isYes := strings.Contains(low, "haan") || strings.Contains(low, "han") || strings.Contains(low, "yes") ||
		strings.Contains(transcript, "हाँ") || strings.Contains(transcript, "हां") || strings.Contains(transcript, "जी")

	isOnlyCommand := (strings.Contains(low, "apply") || strings.Contains(transcript, "अप्लाई") || strings.Contains(low, "upload")) && !isNo && !isYes

	switch slug {
	case "pm-kisan":
		if _, ok := existing["family_govt_employee_or_taxpayer"]; !ok && !isOnlyCommand {
			if isNo {
				out["family_govt_employee_or_taxpayer"] = false
			} else if isYes {
				out["family_govt_employee_or_taxpayer"] = true
			}
		}
	case "ladli-behna":
		if strings.Contains(low, "married") || strings.Contains(low, "shadi") || strings.Contains(transcript, "विवाहित") {
			out["marital_status"] = "Married"
		} else if strings.Contains(low, "widow") || strings.Contains(transcript, "विधवा") {
			out["marital_status"] = "Widowed"
		}
		if _, ok := existing["owns_four_wheeler_or_excess_land"]; !ok && !isOnlyCommand {
			if isNo {
				out["owns_four_wheeler_or_excess_land"] = false
			} else if isYes {
				out["owns_four_wheeler_or_excess_land"] = true
			}
		}
	case "ayushman-bharat":
		if num := extractFirstInt(transcript); num > 0 && num < 20 {
			out["family_member_count"] = num
		}
	case "pm-mudra":
		if strings.Contains(low, "tailor") || strings.Contains(low, "silai") || strings.Contains(transcript, "सिलाई") {
			out["business_activity"] = "Tailoring & Garments"
		} else if strings.Contains(low, "shop") || strings.Contains(low, "dukan") || strings.Contains(low, "kirana") || strings.Contains(transcript, "दुकान") {
			out["business_activity"] = "Small Retail Shop"
		}
		if amt := extractFirstInt(transcript); amt >= 5000 {
			out["requested_loan_amount_inr"] = amt
		}
		if _, ok := existing["has_existing_loan_default"]; !ok && !isOnlyCommand {
			if isNo {
				out["has_existing_loan_default"] = false
			} else if isYes {
				out["has_existing_loan_default"] = true
			}
		}
	case "pm-awas-gramin":
		if _, ok := existing["current_housing_kutcha_or_houseless"]; !ok && !isOnlyCommand {
			if isYes || strings.Contains(low, "kutcha") || strings.Contains(transcript, "कच्च") {
				out["current_housing_kutcha_or_houseless"] = true
			} else if isNo {
				out["current_housing_kutcha_or_houseless"] = false
			}
		}
	}
}

func checkDeterministicExclusion(scheme *models.Scheme, facts map[string]any) string {
	if scheme == nil {
		return ""
	}
	if reqGender, ok := scheme.EligibilityRules["required_gender"].(string); ok && reqGender != "" {
		if g, ok := facts["gender"].(string); ok && g != "" && !strings.EqualFold(g, reqGender) {
			return "gender_mismatch"
		}
	}
	if maxIncome, ok := toFloat(scheme.EligibilityRules["max_annual_income_inr"]); ok && maxIncome > 0 {
		if inc, ok := toFloat(facts["annual_income_inr"]); ok && inc > maxIncome {
			return "income_exceeds_limit"
		}
	}
	return ""
}

func collectCitations(chunks []models.SchemeChunk, slug string, max int) []models.Citation {
	var out []models.Citation
	for _, ch := range chunks {
		if slug != "" && ch.SchemeSlug != slug {
			continue
		}
		snippet := ch.Content
		if len(snippet) > 220 {
			snippet = snippet[:220] + "..."
		}
		out = append(out, models.Citation{
			ChunkID:    ch.ID,
			SchemeSlug: ch.SchemeSlug,
			Section:    ch.SectionTitle,
			Snippet:    snippet,
			Similarity: math.Round(ch.Similarity*1000) / 1000,
		})
		if len(out) >= max {
			break
		}
	}
	return out
}

func findScheme(schemes []models.Scheme, slug string) *models.Scheme {
	for i := range schemes {
		if schemes[i].Slug == slug {
			return &schemes[i]
		}
	}
	return nil
}

func mergeFactMaps(maps ...map[string]any) map[string]any {
	out := make(map[string]any)
	for _, m := range maps {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

func makeSet(items []string) map[string]bool {
	s := make(map[string]bool, len(items))
	for _, it := range items {
		s[it] = true
	}
	return s
}

func expandBilingualConcepts(text string) string {
	low := strings.ToLower(text)
	var b strings.Builder
	b.WriteString(low)
	synonyms := map[string]string{
		"किसान":     " kisan farmer agriculture land pm-kisan ",
		"কিষাণ":     " kisan farmer agriculture land pm-kisan ",
		"கிசான்":     " kisan farmer agriculture land pm-kisan ",
		"కిసాన్":     " kisan farmer agriculture land pm-kisan ",
		"કિસાન":     " kisan farmer agriculture land pm-kisan ",
		"ಕಿಸಾನ್":     " kisan farmer agriculture land pm-kisan ",
		"ਕਿਸਾਨ":     " kisan farmer agriculture land pm-kisan ",
		"കിസാൻ":     " kisan farmer agriculture land pm-kisan ",
		"କିସାନ":     " kisan farmer agriculture land pm-kisan ",
		"kisan":     " farmer agriculture land pm-kisan ",
		"खेत":       " land agriculture farmer kisan ",
		"मछली":      " fishery fisheries fisherman matsya ",
		"छात्रवृत्ति": " scholarship student education stipend ",
		"पढ़ाई":     " education student scholarship ",
		"लाड़ली":    " ladli behna woman mp financial samagra ",
		"लाडली":     " ladli behna woman mp financial samagra ",
		"लाडकी":     " ladli behna woman mp financial ",
		"behna":     " ladli woman mp ",
		"महिला":     " woman female ladli behna ",
		"विधवा":     " widow pension woman destitution ",
		"पेंशन":     " pension senior citizen old age widow ",
		"आयुष्मान":  " ayushman pmjay health hospital medical ",
		"ஆயுஷ்மான்": " ayushman pmjay health hospital medical ",
		"ఆయుష్మాన్": " ayushman pmjay health hospital medical ",
		"આયુષ્માન":  " ayushman pmjay health hospital medical ",
		"इलाज":      " hospital health treatment ayushman ",
		"अस्पताल":   " hospital health ayushman ",
		"मुद्रा":    " mudra loan business msme ",
		"মুদ্রা":     " mudra loan business msme ",
		"முத்ரா":     " mudra loan business msme ",
		"ముద్రా":     " mudra loan business msme ",
		"મુદ્રા":     " mudra loan business msme ",
		"लोन":       " loan mudra credit ",
		"व्यापार":   " business enterprise mudra msme ",
		"सिलाई":     " tailoring business mudra ",
		"दुकान":     " shop retail business mudra ",
		"आवास":      " awas house housing rural pucca kutcha ",
		"আবাস":      " awas house housing rural pucca kutcha ",
		"घर":        " house housing awas kutcha ",
		"मकान":      " house housing awas ",
		"सोलर":      " solar energy pump electricity ",
		"दिव्यांग":   " disability divyang handicapped ",
	}
	for k, exp := range synonyms {
		if strings.Contains(text, k) || strings.Contains(low, k) {
			b.WriteString(exp)
		}
	}
	return b.String()
}

func tokenize(s string) []string {
	re := regexp.MustCompile(`[\p{L}\p{N}-]+`)
	return re.FindAllString(strings.ToLower(s), -1)
}

func addHashedFeature(vec []float32, feature string, weight float32) {
	h := fnv.New32a()
	_, _ = h.Write([]byte(feature))
	idx := int(h.Sum32()) % len(vec)
	vec[idx] += weight
}

func normalizeVector(v []float32) []float32 {
	var sum float64
	for _, val := range v {
		sum += float64(val * val)
	}
	if sum == 0 {
		return v
	}
	norm := float32(math.Sqrt(sum))
	out := make([]float32, len(v))
	for i, val := range v {
		out[i] = val / norm
	}
	return out
}

func cleanJSONBlock(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

func extractInlineTestOverrides(raw string, fields map[string]any, issuedAt, expiresAt *string) {
	for _, line := range strings.Split(raw, "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(strings.ToLower(k))
		val := strings.TrimSpace(v)
		switch key {
		case "full_name", "name":
			fields["full_name"] = val
		case "annual_income_inr", "income":
			if n, err := strconv.Atoi(val); err == nil {
				fields["annual_income_inr"] = n
			}
		case "ifsc_code", "ifsc":
			fields["ifsc_code"] = strings.ToUpper(val)
		case "samagra_id":
			fields["samagra_id"] = val
		case "ration_card_number":
			fields["ration_card_number"] = val
		case "caste_category":
			fields["caste_category"] = val
		case "pan_number":
			fields["pan_number"] = strings.ToUpper(val)
		case "issued_at":
			*issuedAt = val
		case "expires_at":
			*expiresAt = val
		}
	}
}

func extractFirstInt(s string) int {
	re := regexp.MustCompile(`\d+`)
	match := re.FindString(s)
	if match == "" {
		return 0
	}
	n, _ := strconv.Atoi(match)
	return n
}

func isMostlyPrintableText(s string) bool {
	for _, r := range s {
		if r == 0 || (r < 32 && r != '\n' && r != '\r' && r != '\t') {
			return false
		}
	}
	return true
}

func toFloat(v any) (float64, bool) {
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
