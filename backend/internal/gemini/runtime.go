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
