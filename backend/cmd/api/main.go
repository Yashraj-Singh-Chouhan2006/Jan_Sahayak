package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/agent"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/config"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/handler"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/rag"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/storage"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
)

func main() {
	ctx := context.Background()
	cfg := config.Load()

	// 1. Initialize AI client (Live Gemini API if GEMINI_API_KEY set, else local OCR + RAG fallback)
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
			log.Fatalf("failed to init Gemini client: %v", err)
		}
		ai = live
	} else {
		ai = gemini.NewDemoFallbackClient(cfg.GeminiEmbeddingDim)
	}

	// 2. Initialize Store (Supabase Postgres+pgvector if SUPABASE_DATABASE_URL set, else MemoryStore)
	var st store.Store
	var embedder rag.Embedder = ai
	if cfg.SupabaseDatabaseURL != "" {
		pg, err := store.NewPostgresStore(ctx, cfg.SupabaseDatabaseURL)
		if err != nil {
			log.Fatalf("failed to connect to Supabase Postgres: %v", err)
		}
		st = pg
	} else {
		mem := store.NewMemoryStore()
		st = mem
		// Use fast local hybrid embedder for the 2,066-scheme in-memory index so startup stays < 2s.
		embedder = gemini.NewDemoFallbackClient(cfg.GeminiEmbeddingDim)
		schemesCount, chunksCount, err := rag.IngestFullKnowledgeBase(ctx, cfg.SchemesDir, "", embedder, mem, 0)
		if err != nil {
			log.Fatalf("failed to ingest scheme guidelines from %s: %v", cfg.SchemesDir, err)
		}
		log.Printf("[startup] auto-ingested %d schemes (%d RAG chunks) into memory store", schemesCount, chunksCount)
	}
	defer st.Close()

	// 3. Initialize Object Storage (Supabase Storage if configured, else memory object store)
	var objStore storage.ObjectStorage
	if cfg.SupabaseURL != "" && cfg.SupabaseServiceKey != "" {
		objStore = storage.NewSupabaseStorage(cfg.SupabaseURL, cfg.SupabaseServiceKey, cfg.SupabaseStorageBucket)
	} else {
		objStore = storage.NewMemoryObjectStorage()
	}

	// 4. Wire RAG Retriever & Voice-to-Form Agent Orchestrator
	retriever := rag.NewRetriever(embedder, st)
	orchestrator := agent.NewOrchestrator(st, ai, retriever)

	router := handler.NewRouter(handler.Dependencies{
		Store:          st,
		AI:             ai,
		Storage:        objStore,
		Retriever:      retriever,
		Orchestrator:   orchestrator,
		AllowedOrigins: cfg.CORSAllowedOrigins,
		JWTSecret:      cfg.SupabaseJWTSecret,
		DemoMode:       cfg.DemoMode,
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("JanSahayak API listening on http://localhost:%s (store=%s, ai=%s, storage=%s, demo_mode=%v)",
			cfg.Port, st.Mode(), ai.ProviderName(), objStore.Mode(), cfg.DemoMode)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	log.Println("JanSahayak API stopped cleanly")
}
