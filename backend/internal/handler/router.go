package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/agent"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/middleware"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/portal"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/rag"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/storage"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
)

// Dependencies groups concrete runtime services injected into the HTTP router.
type Dependencies struct {
	Store              store.Store
	AI                 gemini.AIClient
	SwitchableAI       *gemini.SwitchableClient
	Storage            storage.ObjectStorage
	Retriever          *rag.Retriever
	Orchestrator       *agent.Orchestrator
	AllowedOrigins     []string
	JWTSecret          string
	OTPJWTSecret       string
	CSCOperatorPhones  []string
	DemoMode           bool
	Env                string
	FrontendURL        string
	FirebaseProjectID  string
	FirebaseWebAPIKey  string
	FirebaseAuthDomain string
	FirebaseAppID      string
	GenModel           string
	AudioModel         string
	EmbedModel         string
	EmbedDim           int
}

// NewRouter constructs the chi HTTP router with CORS, logging, root landing, healthz, auth, and /api/v1 endpoints.
func NewRouter(deps Dependencies) http.Handler {
	r := chi.NewRouter()
	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(chimw.Logger)
	r.Use(chimw.Recoverer)
	r.Use(chimw.Timeout(60 * time.Second))
	r.Use(middleware.CORS(deps.AllowedOrigins))

	otpSecret := strings.TrimSpace(deps.OTPJWTSecret)
	if otpSecret == "" {
		otpSecret = strings.TrimSpace(deps.JWTSecret)
	}
	if otpSecret == "" && deps.DemoMode {
		otpSecret = ephemeralRouterSecret()
	}
	deps.OTPJWTSecret = otpSecret

	healthH := &HealthHandler{
		Store:       deps.Store,
		AI:          deps.AI,
		Switchable:  deps.SwitchableAI,
		Storage:     deps.Storage,
		DemoMode:    deps.DemoMode,
		FrontendURL: deps.FrontendURL,
	}
	sysH := &SystemHandler{
		Switchable: deps.SwitchableAI,
		AI:         deps.AI,
		DemoMode:   deps.DemoMode,
		GenModel:   deps.GenModel,
		AudioModel: deps.AudioModel,
		EmbedModel: deps.EmbedModel,
		EmbedDim:   deps.EmbedDim,
	}
	authH := NewAuthHandler(deps)
	schemeH := &SchemeHandler{
		Store:     deps.Store,
		Retriever: deps.Retriever,
	}
	citizenH := &CitizenHandler{
		Store:   deps.Store,
		Storage: deps.Storage,
	}
	docH := &DocumentHandler{
		Store:   deps.Store,
		AI:      deps.AI,
		Storage: deps.Storage,
	}
	voiceH := &VoiceHandler{
		Orchestrator: deps.Orchestrator,
		AI:           deps.AI,
	}
	reg := portal.NewDefaultRegistry()
	appH := &ApplicationHandler{Store: deps.Store, Registry: reg}
	portalAI := deps.AI
	if deps.SwitchableAI != nil {
		portalAI = deps.SwitchableAI
	}
	portalH := &PortalHandler{
		Store:    deps.Store,
		Registry: reg,
		AI:       portalAI,
	}
	cscH := &CSCHandler{
		Store:      deps.Store,
		DocHandler: docH,
	}

	r.Get("/", healthH.Root)
	r.Get("/healthz", healthH.Get)

	r.Route("/api/v1", func(api chi.Router) {
		// Public auth & discovery endpoints
		api.Get("/system/ai", sysH.GetAIStatus)
		api.Get("/auth/config", authH.GetConfig)
		api.Post("/auth/otp/send", authH.SendOTP)
		api.Post("/auth/otp/verify", authH.VerifyOTP)
		api.Post("/auth/firebase", authH.VerifyFirebase)
		api.Post("/auth/logout", authH.Logout)

		// Public scheme catalog, language list & document lineup definitions
		api.Get("/schemes", schemeH.List)
		api.Get("/schemes/{slug}", schemeH.GetBySlug)
		api.Get("/languages", schemeH.ListLanguages)
		api.Get("/voice/tts", voiceH.TTS)
		api.Get("/document-types", docH.Catalog)
		api.Get("/portal-registry", portalH.ListRegistry)
		api.Get("/portal-registry/{slug}", portalH.GetRegistryEntry)
		api.Get("/applications/{appId}/portal-session/frame", portalH.GetLiveFrame)
		api.Get("/applications/{appId}/portal-session/status", portalH.GetSessionStatus)
		api.Post("/applications/{appId}/portal-session/control", portalH.ControlLiveSession)
		api.Post("/portal/next-action", portalH.NextPortalAction)
		api.Post("/portal/agent-step", portalH.AgentBrainStep)
		api.Post("/portal/ai-monitor", portalH.AIMonitorStep)

		// Authenticated endpoints (OTP/Supabase Bearer JWT; or X-Demo-Role in local DEMO_MODE)
		api.Group(func(protected chi.Router) {
			protected.Use(middleware.RequireAuth(middleware.AuthConfig{
				JWTSecret:    deps.JWTSecret,
				OTPJWTSecret: otpSecret,
				DemoMode:     deps.DemoMode,
			}))

			protected.Post("/system/ai", sysH.ConfigureAI)
			protected.Get("/auth/me", authH.Me)

			protected.Get("/rag/search", schemeH.SearchRAG)

			protected.Post("/citizens", citizenH.Create)
			protected.Get("/citizens", citizenH.List)
			protected.Get("/citizens/{citizenId}", citizenH.Get)
			protected.Patch("/citizens/{citizenId}", citizenH.Update)
			protected.Delete("/citizens/{citizenId}", citizenH.Delete)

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
			protected.Post("/applications/{appId}/portal-session/prepare", portalH.PrepareSession)
			protected.Post("/applications/{appId}/portal-session/launch", portalH.LaunchBrowserSession)
			protected.Post("/applications/{appId}/portal-session/state", portalH.UpdateSessionState)
			protected.Post("/applications/{appId}/portal-session/confirm", portalH.ConfirmSubmission)

			protected.Get("/csc/dashboard", cscH.Dashboard)
			protected.Post("/csc/batch-upload", cscH.BatchUpload)
		})
	})

	return r
}
