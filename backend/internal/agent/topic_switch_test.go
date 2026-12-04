package agent_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/agent"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/middleware"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/rag"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
)

func setupTopicOrchestratorTest(t *testing.T) (context.Context, *agent.Orchestrator, models.UserClaims, *store.MemoryStore) {
	t.Helper()
	ctx := context.Background()
	mem := store.NewMemoryStore()
	ai := gemini.NewDemoFallbackClient(1536)

	schemesDir := filepath.Join("..", "..", "data", "schemes")
	mySchemePath := rag.ResolveMySchemeDatasetPath()
	if _, _, err := rag.IngestFullKnowledgeBase(ctx, schemesDir, mySchemePath, ai, mem, 0); err != nil {
		t.Fatalf("ingest failed: %v", err)
	}

	retriever := rag.NewRetriever(ai, mem)
	orch := agent.NewOrchestrator(mem, ai, retriever)
	claims := models.UserClaims{
		UserID: middleware.DemoCitizenUserID,
		Role:   "citizen",
		Phone:  "+919826012345",
	}
	return ctx, orch, claims, mem
}

func TestConversationTopicSwitchingAndIsolationRegression(t *testing.T) {
	ctx, orch, claims, mem := setupTopicOrchestratorTest(t)

	// 1. Start PM-KISAN context + follow-up eligibility
	r1, err := orch.HandleVoiceTurn(ctx, claims, models.VoiceTurnRequest{
		CitizenID:  store.DemoRameshCitizenID,
		Transcript: "Explain PM-KISAN",
		Language:   "en-IN",
	})
	if err != nil {
		t.Fatalf("turn 1 failed: %v", err)
	}
	convID := r1.ConversationID
	if len(r1.MatchedSchemes) == 0 || r1.MatchedSchemes[0].Slug != "pm-kisan" {
		t.Fatalf("expected initial scheme pm-kisan, got %+v", r1.MatchedSchemes)
	}

	r2, err := orch.HandleVoiceTurn(ctx, claims, models.VoiceTurnRequest{
		CitizenID:      store.DemoRameshCitizenID,
		ConversationID: convID,
		Transcript:     "Who is eligible?",
		Language:       "en-IN",
	})
	if err != nil {
		t.Fatalf("turn 2 failed: %v", err)
	}
	if len(r2.MatchedSchemes) == 0 || r2.MatchedSchemes[0].Slug != "pm-kisan" {
		t.Fatalf("expected follow-up to continue pm-kisan, got %+v", r2.MatchedSchemes)
	}
	if !strings.Contains(strings.ToLower(r2.ReplyEn), "land") && !strings.Contains(strings.ToLower(r2.ReplyEn), "farmer") {
		t.Fatalf("expected eligibility follow-up grounded in PM-KISAN, got: %q", r2.ReplyEn)
	}

	// 2. Explicit topic switch: PM-KISAN -> Ayushman Bharat
	r3, err := orch.HandleVoiceTurn(ctx, claims, models.VoiceTurnRequest{
		CitizenID:      store.DemoRameshCitizenID,
		ConversationID: convID,
		Transcript:     "Now explain Ayushman Bharat",
		Language:       "en-IN",
	})
	if err != nil {
		t.Fatalf("turn 3 failed: %v", err)
	}
	if len(r3.MatchedSchemes) == 0 || r3.MatchedSchemes[0].Slug != "ayushman-bharat" {
		t.Fatalf("expected switch to ayushman-bharat (not trapped in pm-kisan), got %+v", r3.MatchedSchemes)
	}

	// 3. Follow-up on Ayushman Bharat ("What documents are required?") -> MUST answer Ayushman docs, NOT PM-KISAN!
	r4, err := orch.HandleVoiceTurn(ctx, claims, models.VoiceTurnRequest{
		CitizenID:      store.DemoRameshCitizenID,
		ConversationID: convID,
		Transcript:     "What documents are required?",
		Language:       "en-IN",
	})
	if err != nil {
		t.Fatalf("turn 4 failed: %v", err)
	}
	if len(r4.MatchedSchemes) == 0 || r4.MatchedSchemes[0].Slug != "ayushman-bharat" {
		t.Fatalf("expected Ayushman Bharat continuation on required docs, got %+v", r4.MatchedSchemes)
	}
	if strings.Contains(r4.ReplyEn, "PM-KISAN") {
		t.Fatalf("stale PM-KISAN leaked into Ayushman documents answer: %q", r4.ReplyEn)
	}

	// 4. Compare both schemes ("Compare both schemes") -> retrieves BOTH ayushman-bharat & pm-kisan
	r5, err := orch.HandleVoiceTurn(ctx, claims, models.VoiceTurnRequest{
		CitizenID:      store.DemoRameshCitizenID,
		ConversationID: convID,
		Transcript:     "Compare both schemes",
		Language:       "en-IN",
	})
	if err != nil {
		t.Fatalf("turn 5 failed: %v", err)
	}
	seenSlugs := map[string]bool{}
	for _, ms := range r5.MatchedSchemes {
		seenSlugs[ms.Slug] = true
	}
	if !seenSlugs["pm-kisan"] || !seenSlugs["ayushman-bharat"] {
		t.Fatalf("expected both pm-kisan and ayushman-bharat in comparison, got %+v", seenSlugs)
	}

	// 5. Explicitly switch back / return to PM-KISAN
	r6, err := orch.HandleVoiceTurn(ctx, claims, models.VoiceTurnRequest{
		CitizenID:      store.DemoRameshCitizenID,
		ConversationID: convID,
		Transcript:     "Return to PM-KISAN",
		Language:       "en-IN",
	})
	if err != nil {
		t.Fatalf("turn 6 failed: %v", err)
	}
	if len(r6.MatchedSchemes) == 0 || r6.MatchedSchemes[0].Slug != "pm-kisan" {
		t.Fatalf("expected return to pm-kisan, got %+v", r6.MatchedSchemes)
	}

	// 6. Ambiguous farmer scheme query -> breaks out of single-scheme lock cleanly & asks clarification
	r7, err := orch.HandleVoiceTurn(ctx, claims, models.VoiceTurnRequest{
		CitizenID:      store.DemoRameshCitizenID,
		ConversationID: convID,
		Transcript:     "Tell me about farmer schemes",
		Language:       "en-IN",
	})
	if err != nil {
		t.Fatalf("turn 7 failed: %v", err)
	}
	if r7.Intent != "DISCOVER" || len(r7.FollowUpQuestions) == 0 {
		t.Fatalf("expected broad DISCOVER clarification on 'farmer schemes', got intent=%s followups=%d", r7.Intent, len(r7.FollowUpQuestions))
	}

	// 7. New unrelated non-scheme question -> clears sticky active scheme cleanly
	r8, err := orch.HandleVoiceTurn(ctx, claims, models.VoiceTurnRequest{
		CitizenID:      store.DemoRameshCitizenID,
		ConversationID: convID,
		Transcript:     "What is the weather in Bhopal tomorrow?",
		Language:       "en-IN",
	})
	if err != nil {
		t.Fatalf("turn 8 failed: %v", err)
	}
	if r8.Intent != "OUT_OF_SCOPE" {
		t.Fatalf("expected OUT_OF_SCOPE on weather query, got %s", r8.Intent)
	}
	conv, _ := mem.GetConversation(ctx, claims, convID)
	if conv.ActiveSchemeSlug != "" {
		t.Fatalf("expected empty ActiveSchemeSlug after OUT_OF_SCOPE, got %q", conv.ActiveSchemeSlug)
	}

	// 8. Language persistence across topic switch (select Marathi -> ask PM-KISAN -> switch to Ayushman)
	r9, err := orch.HandleVoiceTurn(ctx, claims, models.VoiceTurnRequest{
		CitizenID:  store.DemoRameshCitizenID,
		Transcript: "पीएम-किसान योजनेबद्दल माहिती सांगा",
		Language:   "mr-IN",
	})
	if err != nil {
		t.Fatalf("Marathi turn 1 failed: %v", err)
	}
	if r9.Language != "mr-IN" || strings.Contains(r9.ReplyLocalized, "[मराठी]") {
		t.Fatalf("expected authentic Marathi reply without fake prefix, got lang=%s reply=%q", r9.Language, r9.ReplyLocalized)
	}
	r10, err := orch.HandleVoiceTurn(ctx, claims, models.VoiceTurnRequest{
		CitizenID:      store.DemoRameshCitizenID,
		ConversationID: r9.ConversationID,
		Transcript:     "आयुष्मान भारत योजनेबद्दल सांगा",
	})
	if err != nil {
		t.Fatalf("Marathi turn 2 failed: %v", err)
	}
	if r10.Language != "mr-IN" || len(r10.MatchedSchemes) == 0 || r10.MatchedSchemes[0].Slug != "ayushman-bharat" {
		t.Fatalf("expected persistent mr-IN + switch to ayushman-bharat, got lang=%s matched=%+v", r10.Language, r10.MatchedSchemes)
	}
}
