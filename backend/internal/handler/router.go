package handler

import (
	"net/http"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/agent"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/middleware"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/rag"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/storage"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
)

// Dependencies groups concrete runtime services injected into the HTTP router.
type Dependencies struct {
	Store          store.Store
	AI             gemini.AIClient
	Storage        storage.ObjectStorage
	Retriever      *rag.Retriever
	Orchestrator   *agent.Orchestrator
	AllowedOrigins []string
	JWTSecret      string
	DemoMode       bool
}

// NewRouter constructs the chi HTTP router with CORS, logging, healthz, and /api/v1 endpoints.
func NewRouter(deps Dependencies) http.Handler {
	r := chi.NewRouter()
	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(chimw.Logger)
	r.Use(chimw.Recoverer)
	r.Use(chimw.Timeout(60 * time.Second))
	r.Use(middleware.CORS(deps.AllowedOrigins))

	healthH := &HealthHandler{
		Store:    deps.Store,
		AI:       deps.AI,
		Storage:  deps.Storage,
		DemoMode: deps.DemoMode,
	}
	schemeH := &SchemeHandler{
		Store:     deps.Store,
		Retriever: deps.Retriever,
	}
	citizenH := &CitizenHandler{Store: deps.Store}
	docH := &DocumentHandler{
		Store:   deps.Store,
		AI:      deps.AI,
		Storage: deps.Storage,
	}
	voiceH := &VoiceHandler{
		Orchestrator: deps.Orchestrator,
		AI:           deps.AI,
	}
	appH := &ApplicationHandler{Store: deps.Store}
	cscH := &CSCHandler{
		Store:      deps.Store,
		DocHandler: docH,
	}

	r.Get("/healthz", healthH.Get)

	r.Route("/api/v1", func(api chi.Router) {
		// Public scheme catalog, language list & document lineup definitions
		api.Get("/schemes", schemeH.List)
		api.Get("/schemes/{slug}", schemeH.GetBySlug)
		api.Get("/languages", schemeH.ListLanguages)
		api.Get("/document-types", docH.Catalog)

		// Authenticated endpoints (JWT verified in live mode; X-Demo-Role in local DEMO_MODE)
		api.Group(func(protected chi.Router) {
			protected.Use(middleware.RequireAuth(middleware.AuthConfig{
				JWTSecret: deps.JWTSecret,
				DemoMode:  deps.DemoMode,
			}))

			protected.Get("/rag/search", schemeH.SearchRAG)

			protected.Post("/citizens", citizenH.Create)
			protected.Get("/citizens", citizenH.List)
			protected.Get("/citizens/{citizenId}", citizenH.Get)
			protected.Patch("/citizens/{citizenId}", citizenH.Update)

			protected.Post("/citizens/{citizenId}/documents", docH.Upload)
			protected.Get("/citizens/{citizenId}/documents", docH.ListByCitizen)
			protected.Get("/citizens/{citizenId}/lineup", docH.Lineup)
			protected.Patch("/documents/{docId}/verify", docH.Verify)
			protected.Delete("/documents/{docId}", docH.Delete)

			protected.Post("/voice/turn", voiceH.Turn)
			protected.Post("/voice/turn-audio", voiceH.TurnAudio)

			protected.Post("/applications/autofill", appH.Autofill)
			protected.Get("/applications", appH.List)
			protected.Get("/applications/{appId}", appH.Get)
			protected.Patch("/applications/{appId}", appH.Update)
			protected.Post("/applications/{appId}/submit", appH.Submit)
			protected.Get("/applications/{appId}/pdf", appH.DownloadPDF)

			protected.Get("/csc/dashboard", cscH.Dashboard)
			protected.Post("/csc/batch-upload", cscH.BatchUpload)
		})
	})

	return r
}
