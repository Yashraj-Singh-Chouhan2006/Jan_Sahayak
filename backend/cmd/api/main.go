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
	if err := cfg.Validate(); err != nil {
		log.Fatalf("[startup] configuration error: %v", err)
	}

	// 1. Initialize Switchable AI client (Live Gemini if key set -> Ollama if running -> Local fallback)
	fallbackAI := gemini.NewDemoFallbackClient(cfg.GeminiEmbeddingDim)
	var switchableAI *gemini.SwitchableClient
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
			log.Printf("[startup] warning: failed to init Gemini client (%v), using local fallback until configured", err)
			switchableAI = gemini.NewSwitchableClient(fallbackAI, fallbackAI, false, "local_fallback", "extractive-rag")
		} else {
			probeCtx, cancelProbe := context.WithTimeout(ctx, 20*time.Second)
			genModel, genErr := live.ResolveWorkingModel(probeCtx, cfg.GeminiGenerationModel, "gemini-2.5-flash", "gemini-2.5-flash-lite")
			embModel, embErr := live.ResolveWorkingEmbeddingModel(probeCtx, cfg.GeminiEmbeddingModel, "gemini-embedding-001", "text-embedding-004")
			cancelProbe()
			if genErr != nil || embErr != nil {
				log.Printf("[startup] warning: Gemini model probe failed (genErr=%v embErr=%v); using local fallback until fixed", genErr, embErr)
				switchableAI = gemini.NewSwitchableClient(fallbackAI, fallbackAI, false, "local_fallback", "extractive-rag")
			} else {
				switchableAI = gemini.NewSwitchableClient(live, fallbackAI, true, "gemini", genModel)
				log.Printf("[startup] Gemini live active: gen=%s embed=%s (%dd)", genModel, embModel, cfg.GeminiEmbeddingDim)
			}
		}
	} else if cfg.GroqAPIKey != "" {
		gq := gemini.NewGroqClient(cfg.GroqAPIKey, cfg.GroqModel, fallbackAI)
		switchableAI = gemini.NewSwitchableClient(gq, fallbackAI, true, "groq", cfg.GroqModel)
		log.Printf("[startup] Groq live active: model=%s", cfg.GroqModel)
	} else if cfg.OllamaBaseURL != "" {
		ol := gemini.NewOllamaClient(cfg.OllamaBaseURL, cfg.OllamaModel, fallbackAI)
		switchableAI = gemini.NewSwitchableClient(ol, fallbackAI, true, "ollama", cfg.OllamaModel)
	} else {
		switchableAI = gemini.NewSwitchableClient(fallbackAI, fallbackAI, false, "local_fallback", "extractive-rag")
	}

	// 2. Initialize Store (Supabase Postgres+pgvector if SUPABASE_DATABASE_URL set, else MemoryStore)
	var st store.Store
	var embedder rag.Embedder = switchableAI
	if cfg.SupabaseDatabaseURL != "" {
		pg, err := store.NewPostgresStore(ctx, cfg.SupabaseDatabaseURL)
		if err != nil {
			log.Fatalf("failed to connect to Supabase Postgres: %v", err)
		}
		if !switchableAI.IsGenerative() {
			log.Printf("[startup] WARN: Supabase Postgres active without GEMINI_API_KEY — if chunks were ingested with gemini-embedding-001, hashed query vectors will not align semantically.")
		}
		st = pg
	} else {
		mem := store.NewMemoryStore()
		st = mem
		// Keep retrieval embedder consistent with in-memory chunk vectors (even when live Gemini generates chat!).
		embedder = fallbackAI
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
	encStore, encErr := storage.NewEncryptedObjectStorage(objStore, cfg.DocumentEncryptionKey)
	if encErr != nil {
		log.Fatalf("failed to initialize document encryption: %v", encErr)
	}
	if cfg.DocumentEncryptionKey == "" {
		log.Printf("[startup] WARN: DOCUMENT_ENCRYPTION_KEY unset — encrypting raw vault uploads with an ephemeral per-process AES-256-GCM key")
	}
	objStore = encStore

	// 4. Wire RAG Retriever & Voice-to-Form Agent Orchestrator
	retriever := rag.NewRetriever(embedder, st)
	orchestrator := agent.NewOrchestrator(st, switchableAI, retriever)

	router := handler.NewRouter(handler.Dependencies{
		Store:              st,
		AI:                 switchableAI,
		SwitchableAI:       switchableAI,
		Storage:            objStore,
		Retriever:          retriever,
		Orchestrator:       orchestrator,
		AllowedOrigins:     cfg.CORSAllowedOrigins,
		JWTSecret:          cfg.SupabaseJWTSecret,
		OTPJWTSecret:       cfg.AuthJWTSecret,
		CSCOperatorPhones:  cfg.CSCOperatorPhones,
		DemoMode:           cfg.DemoMode,
		Env:                cfg.Env,
		FrontendURL:        cfg.FrontendURL,
		FirebaseProjectID:  cfg.FirebaseProjectID,
		FirebaseWebAPIKey:  cfg.FirebaseWebAPIKey,
		FirebaseAuthDomain: cfg.FirebaseAuthDomain,
		FirebaseAppID:      cfg.FirebaseAppID,
		GenModel:           cfg.GeminiGenerationModel,
		AudioModel:         cfg.GeminiAudioModel,
		EmbedModel:         cfg.GeminiEmbeddingModel,
		EmbedDim:           cfg.GeminiEmbeddingDim,
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("JanSahayak API listening on http://localhost:%s (store=%s, ai=%s, generative=%v, demo_mode=%v)",
			cfg.Port, st.Mode(), switchableAI.ProviderName(), switchableAI.IsGenerative(), cfg.DemoMode)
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
