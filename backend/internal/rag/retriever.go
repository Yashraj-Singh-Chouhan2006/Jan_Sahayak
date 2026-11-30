package rag

import (
	"context"
	"fmt"
	"strings"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
)

// Embedder generates dense vector embeddings for text queries and scheme chunks.
type Embedder interface {
	EmbedText(ctx context.Context, text string) ([]float32, error)
}

// ChunkSearcher queries stored scheme chunks by hybrid lexical+vector similarity and optional filters.
type ChunkSearcher interface {
	SearchSchemeChunks(ctx context.Context, queryText string, queryVec []float32, stateCode, schemeSlug string, limit int) ([]models.SchemeChunk, error)
}

// Retriever performs hybrid metadata + BM25 + vector retrieval over official scheme chunks.
type Retriever struct {
	embedder Embedder
	searcher ChunkSearcher
}

// NewRetriever builds a Retriever backed by an Embedder and ChunkSearcher.
func NewRetriever(embedder Embedder, searcher ChunkSearcher) *Retriever {
	return &Retriever{
		embedder: embedder,
		searcher: searcher,
	}
}

// RetrieveContext embeds the user utterance plus non-PII citizen context and
// fetches the top matching scheme chunks for grounded RAG reasoning.
func (r *Retriever) RetrieveContext(ctx context.Context, citizen *models.Citizen, query string, targetSchemeSlug string, limit int) ([]models.SchemeChunk, error) {
	if limit <= 0 {
		limit = 8
	}

	if targetSchemeSlug == "" {
		targetSchemeSlug = DetectExplicitSchemeSlug(query)
	}

	enriched := buildEnrichedQuery(citizen, query)
	vec, err := r.embedder.EmbedText(ctx, enriched)
	if err != nil {
		return nil, fmt.Errorf("embed rag query: %w", err)
	}

	stateCode := ""
	if citizen != nil && citizen.StateCode != "" {
		stateCode = citizen.StateCode
	}

	chunks, err := r.searcher.SearchSchemeChunks(ctx, enriched, vec, stateCode, targetSchemeSlug, limit)
	if err != nil {
		return nil, fmt.Errorf("search scheme chunks: %w", err)
	}

	// If explicit state filter returned too few chunks (e.g. searching for another state's scheme or national match),
	// retry across all states.
	if len(chunks) == 0 && stateCode != "" {
		chunks, err = r.searcher.SearchSchemeChunks(ctx, enriched, vec, "", targetSchemeSlug, limit)
		if err != nil {
			return nil, fmt.Errorf("fallback search scheme chunks: %w", err)
		}
	}

	return chunks, nil
}

// DetectExplicitSchemeSlug identifies flagship scheme slugs directly when named explicitly.
func DetectExplicitSchemeSlug(text string) string {
	low := strings.ToLower(text)
	switch {
	case strings.Contains(low, "pm-kisan") || strings.Contains(low, "pm kisan") ||
		strings.Contains(low, "kisan samman") || strings.Contains(text, "किसान सम्मान") ||
		strings.Contains(text, "पीएम-किसान") || strings.Contains(text, "पीएम किसान") ||
		strings.Contains(text, "পিএম-কিষাণ") || strings.Contains(text, "பிஎம்-கிசான்") ||
		strings.Contains(text, "పీఎం-కిసాన్") || strings.Contains(text, "પીએમ-કિસાન") ||
		strings.Contains(text, "ಪಿಎಂ-ಕಿಸಾನ್") || strings.Contains(text, "ਪੀਐਮ-ਕਿਸਾਨ") ||
		strings.Contains(text, "പിഎം-കിസാൻ") || strings.Contains(text, "ପିଏମ-କିସାନ"):
		return "pm-kisan"
	case strings.Contains(low, "ladli behna") || strings.Contains(low, "ladli-behna") ||
		strings.Contains(text, "लाड़ली बहना") || strings.Contains(text, "लाडली बहना"):
		return "ladli-behna"
	case strings.Contains(low, "ayushman") || strings.Contains(low, "pmjay") || strings.Contains(low, "pm-jay") ||
		strings.Contains(text, "आयुष्मान") || strings.Contains(text, "आयुष्यमान") ||
		strings.Contains(text, "ஆயுஷ்மான்") || strings.Contains(text, "ఆయుష్మాన్") ||
		strings.Contains(text, "આયુષ્માન"):
		return "ayushman-bharat"
	case strings.Contains(low, "mudra") || strings.Contains(low, "pmmy") ||
		strings.Contains(text, "मुद्रा") || strings.Contains(text, "মুদ্রা") ||
		strings.Contains(text, "முத்ரா") || strings.Contains(text, "ముద్రా") ||
		strings.Contains(text, "મુદ્રા"):
		return "pm-mudra"
	case strings.Contains(low, "pm awas") || strings.Contains(low, "pmay-g") || strings.Contains(low, "pm-awas") ||
		strings.Contains(text, "आवास योजना"):
		return "pm-awas-gramin"
	default:
		return ""
	}
}

func buildEnrichedQuery(citizen *models.Citizen, query string) string {
	expanded := ExpandMultilingualSearchTerms(query)
	if citizen == nil {
		return expanded
	}
	var parts []string
	parts = append(parts, expanded)
	if citizen.StateCode != "" && citizen.StateCode != "ALL" {
		parts = append(parts, citizen.StateCode)
	}
	return strings.Join(parts, " ")
}

// ExpandMultilingualSearchTerms expands Hindi/regional welfare vocabulary into English equivalents
// so hybrid BM25 + vector search matches English MyScheme records cleanly.
func ExpandMultilingualSearchTerms(text string) string {
	low := strings.ToLower(strings.TrimSpace(text))
	var b strings.Builder
	b.WriteString(text)

	expansions := map[string]string{
		"किसान":     " farmer agriculture crop kisan ",
		"kisan":     " farmer agriculture crop kisan ",
		"खेती":      " agriculture farmer crop land ",
		"मछली":      " fishery fisheries fisherman matsya ",
		"छात्रवृत्ति": " scholarship student education stipend ",
		"scholarship": " scholarship student education stipend ",
		"पढ़ाई":     " education student scholarship ",
		"महिला":     " woman women mahila girl female ",
		"विधवा":     " widow pension woman destitution ",
		"पेंशन":     " pension senior citizen old age widow ",
		"pension":   " pension senior citizen old age widow ",
		"बुजुर्ग":   " senior citizen old age pension ",
		"दिव्यांग":   " disability disabled divyang handicapped ",
		"व्यापार":   " business enterprise msme loan entrepreneur ",
		"लोन":       " loan credit microfinance mudra ",
		"रोजगार":    " employment self employment skill entrepreneur ",
		"स्वास्थ्य":  " health medical hospital insurance ",
		"इलाज":      " medical hospital treatment health ",
		"अस्पताल":   " hospital medical treatment health ",
		"घर":        " housing house awas shelter ",
		"मकान":      " housing house awas ",
		"सोलर":      " solar energy pump electricity ",
		"solar":     " solar energy pump renewable ",
		"बेटी":      " girl child daughter sukanya scholarship ",
		"विवाह":     " marriage girl welfare ",
		"मातृत्व":    " maternity pregnant mother nutrition ",
	}
	for k, v := range expansions {
		if strings.Contains(text, k) || strings.Contains(low, k) {
			b.WriteString(v)
		}
	}
	return b.String()
}
