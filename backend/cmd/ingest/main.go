package main

import (
	"context"
	"log"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/config"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/rag"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	cfg := config.Load()

	var ai gemini.AIClient
	if cfg.GeminiAPIKey != "" {
		live, err := gemini.NewLiveGeminiClient(
			ctx,
			cfg.GeminiAPIKey,
			cfg.GeminiGenerationModel,
			cfg.GeminiAudioModel,
			cfg.GeminiEmbeddingModel,
			cfg.GeminiEmbeddingDim,
		)
		if err != nil {
			log.Fatalf("failed to initialize Gemini client: %v", err)
		}
		embModel, err := live.ResolveWorkingEmbeddingModel(ctx, cfg.GeminiEmbeddingModel, "gemini-embedding-001", "text-embedding-004")
		if err != nil {
			log.Fatalf("Gemini embedding verification failed: %v", err)
		}
		log.Printf("Verified Gemini embedder: %s (%dd)", embModel, cfg.GeminiEmbeddingDim)
		ai = live
	} else {
		log.Println("GEMINI_API_KEY not set; using deterministic hybrid embedder")
		ai = gemini.NewDemoFallbackClient(cfg.GeminiEmbeddingDim)
	}

	if cfg.SupabaseDatabaseURL == "" {
		log.Fatalf("SUPABASE_DATABASE_URL is required for standalone cmd/ingest (in-memory mode auto-ingests on server startup)")
	}

	st, err := store.NewPostgresStore(ctx, cfg.SupabaseDatabaseURL)
	if err != nil {
		log.Fatalf("failed to connect to Supabase Postgres: %v", err)
	}
	defer st.Close()

	schemesCount, chunksCount, err := rag.IngestFullKnowledgeBase(ctx, cfg.SchemesDir, "", ai, st, 0)
	if err != nil {
		log.Fatalf("ingestion failed: %v", err)
	}
	log.Printf("Ingestion complete: %d schemes, %d chunks stored in Supabase pgvector", schemesCount, chunksCount)
}
