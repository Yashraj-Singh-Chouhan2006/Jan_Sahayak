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

// ChunkSearcher queries stored scheme chunks by vector similarity and optional filters.
type ChunkSearcher interface {
	SearchSchemeChunks(ctx context.Context, queryVec []float32, stateCode, schemeSlug string, limit int) ([]models.SchemeChunk, error)
}

// Retriever performs hybrid metadata + vector retrieval over official scheme chunks.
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

	chunks, err := r.searcher.SearchSchemeChunks(ctx, vec, stateCode, targetSchemeSlug, limit)
	if err != nil {
		return nil, fmt.Errorf("search scheme chunks: %w", err)
	}

	// If explicit state filter returned too few chunks (e.g., querying a central or cross-state scheme),
	// retry without state restriction.
	if len(chunks) == 0 && stateCode != "" {
		chunks, err = r.searcher.SearchSchemeChunks(ctx, vec, "", targetSchemeSlug, limit)
		if err != nil {
			return nil, fmt.Errorf("fallback search scheme chunks: %w", err)
		}
	}

	return chunks, nil
}

// DetectExplicitSchemeSlug identifies well-known scheme names in Hindi, Hinglish, or English queries.
func DetectExplicitSchemeSlug(text string) string {
	low := strings.ToLower(text)
	switch {
	case strings.Contains(low, "kisan") || strings.Contains(text, "किसान"):
		return "pm-kisan"
	case strings.Contains(low, "ladli") || strings.Contains(low, "behna") || strings.Contains(text, "लाड़ली") || strings.Contains(text, "लाडली"):
		return "ladli-behna"
	case strings.Contains(low, "ayushman") || strings.Contains(low, "pmjay") || strings.Contains(low, "pm-jay") || strings.Contains(text, "आयुष्मान"):
		return "ayushman-bharat"
	case strings.Contains(low, "mudra") || strings.Contains(low, "msme") || strings.Contains(text, "मुद्रा"):
		return "pm-mudra"
	case strings.Contains(low, "awas") || strings.Contains(low, "pmay") || strings.Contains(text, "आवास"):
		return "pm-awas-gramin"
	default:
		return ""
	}
}

func buildEnrichedQuery(citizen *models.Citizen, query string) string {
	if citizen == nil {
		return query
	}
	var parts []string
	parts = append(parts, "User Query: "+strings.TrimSpace(query))
	if citizen.StateCode != "" && citizen.StateCode != "ALL" {
		parts = append(parts, "State: "+citizen.StateCode)
	}
	for _, key := range []string{"occupation", "gender", "caste_category"} {
		if val, ok := citizen.ProfileData[key].(string); ok && val != "" {
			parts = append(parts, fmt.Sprintf("%s: %s", key, val))
		}
	}
	return strings.Join(parts, " | ")
}
