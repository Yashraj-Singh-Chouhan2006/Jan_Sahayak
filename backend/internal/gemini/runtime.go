package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/i18n"
)

// SwitchableClient wraps an active AIClient behind an RWMutex so generative Gemini/Ollama
// providers can be enabled at startup or hot-configured safely during local development.
type SwitchableClient struct {
	mu           sync.RWMutex
	active       AIClient
	fallback     AIClient
	generative     bool
	providerKind   string // "gemini" | "ollama" | "local_fallback"
	modelName      string
	embedModelName string
}

// NewSwitchableClient constructs a runtime-switchable AI client.
func NewSwitchableClient(initial AIClient, fallback AIClient, generative bool, providerKind, modelName string) *SwitchableClient {
	if initial == nil {
		initial = fallback
	}
	embName := "fnv1a-local-1536"
	if g, ok := initial.(*LiveGeminiClient); ok {
		embName = g.embeddingModel
	}
	return &SwitchableClient{
		active:         initial,
		fallback:       fallback,
		generative:     generative,
		providerKind:   providerKind,
		modelName:      modelName,
		embedModelName: embName,
	}
}

func (s *SwitchableClient) ProviderName() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.active.ProviderName()
}

func (s *SwitchableClient) IsGenerative() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.generative
}

func (s *SwitchableClient) Status() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return map[string]any{
		"is_generative":   s.generative,
		"provider_kind":   s.providerKind,
		"provider_name":   s.active.ProviderName(),
		"model":           s.modelName,
		"embedding_model": s.embedModelName,
	}
}

// ConfigureGemini validates and hot-swaps the active AI backend to LiveGeminiClient.
func (s *SwitchableClient) ConfigureGemini(ctx context.Context, apiKey, genModel, audioModel, embedModel string, embedDim int) error {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		s.mu.Lock()
		s.active = s.fallback
		s.generative = false
		s.providerKind = "local_fallback"
		s.modelName = "extractive-rag"
		s.embedModelName = "fnv1a-local-1536"
		s.mu.Unlock()
		return nil
	}
	if genModel == "" {
		genModel = "gemini-2.5-flash"
	}
	if audioModel == "" {
		audioModel = genModel
	}
	if embedModel == "" {
		embedModel = "gemini-embedding-001"
	}
	if embedDim <= 0 {
		embedDim = 1536
	}

	live, err := NewLiveGeminiClient(ctx, apiKey, genModel, audioModel, embedModel, embedDim)
	if err != nil {
		return err
	}

	// Probe preferred model + v1beta fallbacks (via ListModels if needed) to avoid 404 NOT_FOUND across keys.
	probeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	resolvedModel, err := live.ResolveWorkingModel(
		probeCtx,
		genModel,
		"gemini-2.5-flash",
		"gemini-3-flash-preview",
		"gemini-2.5-flash-lite",
		"gemini-2.0-flash",
	)
	if err != nil {
		return fmt.Errorf("Gemini API key check failed: %w", sanitizeGeminiErr(err))
	}
	resolvedEmbed, embedErr := live.ResolveWorkingEmbeddingModel(probeCtx, embedModel, "gemini-embedding-001", "text-embedding-004")
	if embedErr != nil {
		return fmt.Errorf("Gemini embedding model check failed: %w", sanitizeGeminiErr(embedErr))
	}

	s.mu.Lock()
	s.active = live
	s.generative = true
	s.providerKind = "gemini"
	s.modelName = resolvedModel
	s.embedModelName = resolvedEmbed
	s.mu.Unlock()
	return nil
}

func (s *SwitchableClient) EmbedText(ctx context.Context, text string) ([]float32, error) {
	s.mu.RLock()
	client := s.active
	s.mu.RUnlock()
	return client.EmbedText(ctx, text)
}

func (s *SwitchableClient) ExtractDocumentOCR(ctx context.Context, filename, mimeType string, data []byte, docTypeHint string) (*OCRExtractionResult, error) {
	s.mu.RLock()
	client := s.active
	fb := s.fallback
	s.mu.RUnlock()
	res, err := client.ExtractDocumentOCR(ctx, filename, mimeType, data, docTypeHint)
	if err != nil && fb != nil && client != fb {
		log.Printf("WARN live OCR failed (%v); degrading to offline parser without fake placeholders", sanitizeGeminiErr(err))
		return fb.ExtractDocumentOCR(ctx, filename, mimeType, data, docTypeHint)
	}
	return res, err
}

func (s *SwitchableClient) TranscribeAudio(ctx context.Context, mimeType string, data []byte, languageHint string) (string, error) {
	s.mu.RLock()
	client := s.active
	fb := s.fallback
	s.mu.RUnlock()
	res, err := client.TranscribeAudio(ctx, mimeType, data, languageHint)
	if err != nil && fb != nil && client != fb {
		log.Printf("WARN live audio transcription failed (%v); degrading to fallback", sanitizeGeminiErr(err))
		return fb.TranscribeAudio(ctx, mimeType, data, languageHint)
	}
	return res, err
}

func (s *SwitchableClient) RunAgentTurn(ctx context.Context, input AgentPromptInput) (*AgentLLMOutput, error) {
	s.mu.RLock()
	client := s.active
	s.mu.RUnlock()
	return client.RunAgentTurn(ctx, input)
}

// ============================================================================
// OllamaClient — Optional Local Open-Weight Generative AI (OLLAMA_BASE_URL)
// ============================================================================

// OllamaClient powers generative multilingual RAG responses via a local Ollama server.
type OllamaClient struct {
	baseURL  string
	model    string
	fallback AIClient
	http     *http.Client
}

// NewOllamaClient constructs an Ollama generative client backed by local OCR/embedding helpers.
func NewOllamaClient(baseURL, model string, fallback AIClient) *OllamaClient {
	if model == "" {
		model = "qwen2.5:3b"
	}
	return &OllamaClient{
		baseURL:  strings.TrimRight(baseURL, "/"),
		model:    model,
		fallback: fallback,
		http:     &http.Client{Timeout: 45 * time.Second},
	}
}

func (o *OllamaClient) ProviderName() string {
	return fmt.Sprintf("ollama-live (%s)", o.model)
}

func (o *OllamaClient) EmbedText(ctx context.Context, text string) ([]float32, error) {
	return o.fallback.EmbedText(ctx, text)
}

func (o *OllamaClient) ExtractDocumentOCR(ctx context.Context, filename, mimeType string, data []byte, docTypeHint string) (*OCRExtractionResult, error) {
	return o.fallback.ExtractDocumentOCR(ctx, filename, mimeType, data, docTypeHint)
}

func (o *OllamaClient) TranscribeAudio(ctx context.Context, mimeType string, data []byte, languageHint string) (string, error) {
	return o.fallback.TranscribeAudio(ctx, mimeType, data, languageHint)
}

func (o *OllamaClient) RunAgentTurn(ctx context.Context, input AgentPromptInput) (*AgentLLMOutput, error) {
	langSpec := i18n.NormalizeLanguage(input.Language)
	inputBytes, _ := json.Marshal(input)
	prompt := fmt.Sprintf(`You are JanSahayak, a warm, generative, nuanced welfare scheme AI advisor for Indian citizens. Respond in %s (%s).
Handle confusing, uncertain, partial, or contradictory answers empathetically using official scheme chunks and conversation history. Never fabricate eligibility rules. Return ONLY valid JSON matching AgentLLMOutput.
CONTEXT:
%s`, langSpec.NameEn, langSpec.NativeName, string(inputBytes))

	reqBody, _ := json.Marshal(map[string]any{
		"model":  o.model,
		"prompt": prompt,
		"format": "json",
		"stream": false,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.baseURL+"/api/generate", bytes.NewReader(reqBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := o.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ollama generate: %w", err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("ollama HTTP %d: %s", resp.StatusCode, string(raw))
	}

	var olResp struct {
		Response string `json:"response"`
	}
	if err := json.Unmarshal(raw, &olResp); err != nil {
		return nil, fmt.Errorf("decode ollama envelope: %w", err)
	}
	var out AgentLLMOutput
	if err := json.Unmarshal([]byte(cleanJSONBlock(olResp.Response)), &out); err != nil {
		return nil, fmt.Errorf("unmarshal ollama json: %w", err)
	}
	if out.ReplyLocalized == "" {
		out.ReplyLocalized = out.ReplyEn
		if langSpec.Code != "en-IN" && out.ReplyHi != "" {
			out.ReplyLocalized = out.ReplyHi
		}
	}
	return &out, nil
}

// ============================================================================
// GroqClient — Ultra-Fast OpenAI-Compatible Generative AI (GROQ_API_KEY)
// ============================================================================

// GroqClient powers generative multilingual RAG responses via Groq Cloud API.
type GroqClient struct {
	apiKey   string
	model    string
	fallback AIClient
	http     *http.Client
}

// NewGroqClient constructs a Groq generative client backed by local OCR/embedding helpers.
func NewGroqClient(apiKey, model string, fallback AIClient) *GroqClient {
	if strings.TrimSpace(model) == "" {
		model = "llama-3.3-70b-versatile"
	}
	return &GroqClient{
		apiKey:   strings.TrimSpace(apiKey),
		model:    strings.TrimSpace(model),
		fallback: fallback,
		http:     &http.Client{Timeout: 30 * time.Second},
	}
}

func (g *GroqClient) ProviderName() string {
	return fmt.Sprintf("groq-live (%s)", g.model)
}

func (g *GroqClient) EmbedText(ctx context.Context, text string) ([]float32, error) {
	return g.fallback.EmbedText(ctx, text)
}

func (g *GroqClient) ExtractDocumentOCR(ctx context.Context, filename, mimeType string, data []byte, docTypeHint string) (*OCRExtractionResult, error) {
	return g.fallback.ExtractDocumentOCR(ctx, filename, mimeType, data, docTypeHint)
}

func (g *GroqClient) TranscribeAudio(ctx context.Context, mimeType string, data []byte, languageHint string) (string, error) {
	return g.fallback.TranscribeAudio(ctx, mimeType, data, languageHint)
}

func (g *GroqClient) RunAgentTurn(ctx context.Context, input AgentPromptInput) (*AgentLLMOutput, error) {
	langSpec := i18n.NormalizeLanguage(input.Language)
	compact := input
	if len(compact.RetrievedChunks) > 6 {
		compact.RetrievedChunks = compact.RetrievedChunks[:6]
	}
	for i := range compact.RetrievedChunks {
		if len(compact.RetrievedChunks[i].Content) > 380 {
			compact.RetrievedChunks[i].Content = compact.RetrievedChunks[i].Content[:380] + "..."
		}
	}
	if len(compact.CandidateSchemes) > 4 {
		compact.CandidateSchemes = compact.CandidateSchemes[:4]
	}
	if len(compact.History) > 4 {
		compact.History = compact.History[len(compact.History)-4:]
	}
	inputBytes, _ := json.Marshal(compact)

	systemPrompt := fmt.Sprintf(`You are JanSahayak, a warm, concise, multilingual welfare copilot for Indian citizens backed by 2,066+ official MyScheme.gov.in schemes.
Respond strictly in %s (%s / %s).

CRITICAL STYLE & TOPIC RULES:
1. SHORT & TO THE POINT: Keep reply_localized and speech_text brief, crisp, and easy to understand (2-4 short sentences max, or at most 3 short bullet points). NEVER write long paragraphs or walls of text!
2. STRICT TOPIC ISOLATION: Focus ONLY on the current query, TargetSchemeSlugs, and RetrievedChunks. If TopicSwitched=true or IsBroadDiscovery=true (e.g. user previously asked about farming/kisan and now asks about education/housing/health), NEVER mention or mix the previous topic!
3. CONSULTATIVE PROBLEM-TO-APPLY FLOW:
   - LISTEN & CLARIFY: If the citizen shares a situation/problem without naming a scheme and key details (occupation/need, income, age/category) are missing, ask 2-3 very short questions in follow_up_questions (intent="DISCOVER", should_autofill=false).
   - RECOMMEND & ASK: Once you have context (or IsBroadDiscovery=true), list top 2-3 best matching schemes in matched_schemes and ask ONE short line: which scheme should I apply for?
   - AUTO-APPLY: When the citizen chooses a scheme (by name, "1", "pehli wali", or "apply"), set intent="APPLY_SCHEME", target_scheme_slug="<chosen-slug>", should_autofill=true.
4. OUT-OF-SCOPE: Only set intent="OUT_OF_SCOPE" for completely unrelated queries (weather, cricket, recipes, coding). Personal land/income/education/family/housing/health/job statements are ALWAYS in-scope!
5. PURE TARGET LANGUAGE (NO MIXING): Write reply_localized and speech_text 100%% in pure %s (%s) native script. Translate ALL scheme benefits, eligibility points, and questions into natural %s — NEVER mix English sentences, English explanations, or Hinglish into a non-English response (keep only proper scheme acronyms like PM-KISAN if needed). Write speech_text as short, natural spoken prose (no markdown, no URLs, no bullet symbols). Cite ONLY chunk_id and scheme_slug values present in RetrievedChunks.

Return ONLY valid JSON matching this schema:
{
  "intent": "DISCOVER|QA_RAG|CHECK_ELIGIBILITY|APPLY_SCHEME|FOLLOWUP_ANSWER|CONFIRM_SUBMIT|OUT_OF_SCOPE",
  "target_scheme_slug": "slug or empty",
  "reply_localized": "Warm response in %s",
  "reply_hi": "Hindi response",
  "reply_en": "English response",
  "speech_text": "Clean spoken voice response in %s",
  "extracted_answers": {},
  "matched_schemes": [
    {
      "slug": "...",
      "name_en": "...",
      "name_hi": "...",
      "verdict": "ELIGIBLE|CONDITIONALLY_ELIGIBLE|INELIGIBLE|NEEDS_INFO",
      "benefit_summary_en": "...",
      "benefit_summary_hi": "...",
      "satisfied_docs_from_vault": ["aadhaar"],
      "missing_docs": ["caste_certificate"],
      "citations": [{"chunk_id": "...", "scheme_slug": "...", "section": "...", "snippet": "...", "similarity": 0.9}]
    }
  ],
  "follow_up_questions": [
    {"field_key": "...", "question_hi": "...", "question_en": "...", "question_localized": "...", "answer_type": "boolean|string|number"}
  ],
  "should_autofill": false,
  "should_submit": false
}`, langSpec.NameEn, langSpec.NativeName, langSpec.Code, langSpec.NameEn, langSpec.NativeName, langSpec.NameEn, langSpec.NameEn, langSpec.NameEn)

	reqBody, _ := json.Marshal(map[string]any{
		"model":       g.model,
		"temperature": 0.3,
		"response_format": map[string]string{
			"type": "json_object",
		},
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": string(inputBytes)},
		},
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.groq.com/openai/v1/chat/completions", bytes.NewReader(reqBody))
	if err != nil {
		return g.fallback.RunAgentTurn(ctx, input)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+g.apiKey)

	resp, err := g.http.Do(req)
	if err != nil {
		log.Printf("WARN groq request failed (%v); degrading to fallback", err)
		return g.fallback.RunAgentTurn(ctx, input)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 300 {
		log.Printf("WARN groq HTTP %d: %s; degrading to fallback", resp.StatusCode, string(raw))
		return g.fallback.RunAgentTurn(ctx, input)
	}

	var groqResp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &groqResp); err != nil || len(groqResp.Choices) == 0 {
		log.Printf("WARN decode groq envelope failed (%v); degrading to fallback", err)
		return g.fallback.RunAgentTurn(ctx, input)
	}

	var out AgentLLMOutput
	if err := json.Unmarshal([]byte(cleanJSONBlock(groqResp.Choices[0].Message.Content)), &out); err != nil {
		log.Printf("WARN unmarshal groq json failed (%v); degrading to fallback", err)
		return g.fallback.RunAgentTurn(ctx, input)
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
