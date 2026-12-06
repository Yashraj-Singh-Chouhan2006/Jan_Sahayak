package agent_test

import (
	"context"
	"testing"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/agent"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/rag"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
)

func TestConsultativeProblemToAutoApplyFlow(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	ai := gemini.NewDemoFallbackClient(1536)

	if _, _, err := rag.IngestFullKnowledgeBase(ctx, "../../data/schemes", "", ai, mem, 0); err != nil {
		t.Fatalf("ingest schemes: %v", err)
	}

	retriever := rag.NewRetriever(ai, mem)
	orch := agent.NewOrchestrator(mem, ai, retriever)

	claims := models.UserClaims{UserID: "user-consult-1", Role: "citizen"}
	citizen := &models.Citizen{
		ID:           "cit-consult-1",
		FullName:     "Ramesh Verma",
		StateCode:    "MP",
		District:     "Bhopal",
		ConsentGiven: true,
	}
	if err := mem.CreateCitizen(ctx, claims, citizen); err != nil {
		t.Fatalf("create citizen: %v", err)
	}

	// Turn 1: Citizen shares problem/situation without naming a scheme (including land ownership phrasing).
	r1, err := orch.HandleVoiceTurn(ctx, claims, models.VoiceTurnRequest{
		CitizenID:  citizen.ID,
		Transcript: "मेरे पास दो बीघा जमीन है",
		Language:   "hi-IN",
	})
	if err != nil {
		t.Fatalf("turn 1: %v", err)
	}
	if len(r1.FollowUpQuestions) < 2 {
		t.Fatalf("expected clarifying intake questions on turn 1, got %d", len(r1.FollowUpQuestions))
	}
	if r1.ApplicationDraft != nil {
		t.Fatalf("did not expect application draft before recommending schemes")
	}

	// Turn 2: Citizen answers clarifying questions -> Agent recommends best schemes and asks which to apply.
	r2, err := orch.HandleVoiceTurn(ctx, claims, models.VoiceTurnRequest{
		CitizenID:      citizen.ID,
		ConversationID: r1.ConversationID,
		Transcript:     "Main chhota kisan hu, meri aay 80000 hai aur OBC hu",
		Language:       "hi-IN",
	})
	if err != nil {
		t.Fatalf("turn 2: %v", err)
	}
	if len(r2.MatchedSchemes) == 0 {
		t.Fatalf("expected recommended schemes on turn 2, got 0 (reply=%s)", r2.ReplyLocalized)
	}

	// Turn 3: Citizen picks "pehli wali me apply kar do" -> Agent auto-fills application draft!
	r3, err := orch.HandleVoiceTurn(ctx, claims, models.VoiceTurnRequest{
		CitizenID:      citizen.ID,
		ConversationID: r1.ConversationID,
		Transcript:     "Pehli wali me apply kar do",
		Language:       "hi-IN",
	})
	if err != nil {
		t.Fatalf("turn 3: %v", err)
	}
	if r3.ApplicationDraft == nil {
		t.Fatalf("expected auto-filled application draft on turn 3, got nil (intent=%s, reply=%s)", r3.Intent, r3.ReplyLocalized)
	}
	if r3.ApplicationDraft.SchemeSlug != r2.MatchedSchemes[0].Slug {
		t.Fatalf("expected draft for %s, got %s", r2.MatchedSchemes[0].Slug, r3.ApplicationDraft.SchemeSlug)
	}
}
