package rag

import (
	"context"
	"fmt"
	"log"
	"sync"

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
	}

	return len(parsedSchemes), totalChunks, nil
}

// IngestFullKnowledgeBase ingests the real 2,066-scheme MyScheme dataset (if present on disk)
// and overlays curated Markdown guides from schemesDir so both broad 2,066-scheme RAG coverage
// and deep bilingual flagship schemas are available.
func IngestFullKnowledgeBase(ctx context.Context, schemesDir, mySchemePath string, embedder Embedder, upserter SchemeUpserter, maxMySchemes int) (int, int, error) {
	totalSchemes := 0
	totalChunks := 0

	if mySchemePath == "" {
		mySchemePath = ResolveMySchemeDatasetPath()
	}
	if mySchemePath != "" {
		datasetSchemes, err := LoadMySchemeDataset(mySchemePath, maxMySchemes)
		if err != nil {
			log.Printf("[rag-ingest] warning: failed loading MyScheme dataset %s: %v", mySchemePath, err)
		} else {
			// Embed concurrently in-memory / worker pool for fast startup.
			workers := 8
			jobs := make(chan int, len(datasetSchemes))
			var mu sync.Mutex
			var wg sync.WaitGroup
			var firstErr error

			for w := 0; w < workers; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for idx := range jobs {
						ps := &datasetSchemes[idx]
						for j := range ps.Chunks {
							vec, err := embedder.EmbedText(ctx, ps.Chunks[j].Content)
							if err != nil {
								mu.Lock()
								if firstErr == nil {
									firstErr = fmt.Errorf("embed myscheme %s#%d: %w", ps.Scheme.Slug, j, err)
								}
								mu.Unlock()
								return
							}
							ps.Chunks[j].Embedding = vec
						}
						if err := upserter.UpsertSchemeAndChunks(ctx, &ps.Scheme, ps.Chunks); err != nil {
							mu.Lock()
							if firstErr == nil {
								firstErr = err
							}
							mu.Unlock()
							return
						}
						mu.Lock()
						totalSchemes++
						totalChunks += len(ps.Chunks)
						mu.Unlock()
					}
				}()
			}

			for i := range datasetSchemes {
				jobs <- i
			}
			close(jobs)
			wg.Wait()
			if firstErr != nil {
				return totalSchemes, totalChunks, firstErr
			}
			log.Printf("[rag-ingest] indexed %d real MyScheme records (%d chunks) from %s", totalSchemes, totalChunks, mySchemePath)
		}
	}

	// Overlay curated bilingual flagship scheme Markdown guidelines.
	if schemesDir != "" {
		mdSchemes, mdChunks, err := IngestSchemesDir(ctx, schemesDir, embedder, upserter)
		if err != nil {
			return totalSchemes, totalChunks, err
		}
		log.Printf("[rag-ingest] overlaid %d curated flagship Markdown schemes (%d chunks)", mdSchemes, mdChunks)
		totalSchemes += mdSchemes
		totalChunks += mdChunks
	}

	return totalSchemes, totalChunks, nil
}
