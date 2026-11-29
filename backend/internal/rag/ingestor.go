package rag

import (
	"context"
	"fmt"
	"log"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
)

// SchemeUpserter persists scheme metadata and its embedded chunks idempotently.
type SchemeUpserter interface {
	UpsertSchemeAndChunks(ctx context.Context, scheme *models.Scheme, chunks []models.SchemeChunk) error
}

// IngestSchemesDir parses all scheme Markdown guidelines from dir, embeds every chunk
// via Embedder, and upserts them into SchemeUpserter.
func IngestSchemesDir(ctx context.Context, dir string, embedder Embedder, upserter SchemeUpserter) (int, int, error) {
	parsedSchemes, err := LoadSchemesFromDir(dir)
	if err != nil {
		return 0, 0, err
	}

	totalChunks := 0
	for i := range parsedSchemes {
		ps := &parsedSchemes[i]
		for j := range ps.Chunks {
			vec, err := embedder.EmbedText(ctx, ps.Chunks[j].Content)
			if err != nil {
				return 0, 0, fmt.Errorf("embed chunk %s#%d: %w", ps.Scheme.Slug, j, err)
			}
			ps.Chunks[j].Embedding = vec
		}
		if err := upserter.UpsertSchemeAndChunks(ctx, &ps.Scheme, ps.Chunks); err != nil {
			return 0, 0, fmt.Errorf("upsert scheme %s: %w", ps.Scheme.Slug, err)
		}
		totalChunks += len(ps.Chunks)
		log.Printf("[rag-ingest] indexed scheme=%s (%d chunks)", ps.Scheme.Slug, len(ps.Chunks))
	}

	return len(parsedSchemes), totalChunks, nil
}
