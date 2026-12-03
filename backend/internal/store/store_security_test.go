package store_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
)

func runStoreTenantIsolationContract(t *testing.T, st store.Store) {
	t.Helper()
	ctx := context.Background()

	citizenAClaims := models.UserClaims{UserID: "11111111-aaaa-1111-aaaa-111111111111", Role: "citizen"}
	citizenBClaims := models.UserClaims{UserID: "22222222-bbbb-2222-bbbb-222222222222", Role: "citizen"}
	cscAClaims := models.UserClaims{UserID: "33333333-cccc-3333-cccc-333333333333", Role: "csc_operator"}
	cscBClaims := models.UserClaims{UserID: "44444444-dddd-4444-dddd-444444444444", Role: "csc_operator"}
	adminClaims := models.UserClaims{UserID: "55555555-eeee-5555-eeee-555555555555", Role: "admin"}

	// Seed a scheme so applications can reference a real scheme ID cleanly.
	scheme := &models.Scheme{
		Slug:     "test-isolation-scheme",
		NameEn:   "Test Isolation Scheme",
		NameHi:   "परीक्षण योजना",
		Level:    "central",
		IsActive: true,
	}
	if err := st.UpsertSchemeAndChunks(ctx, scheme, nil); err != nil {
		t.Fatalf("seed scheme: %v", err)
	}

	// 1. CreateCitizen: Citizen B CANNOT create a citizen owned by Citizen A.
	spoofCitizen := &models.Citizen{
		ManagedByUserID: citizenAClaims.UserID,
		FullName:        "Spoof Attempt",
		StateCode:       "MP",
		PreferredLang:   "en-IN",
	}
	if err := st.CreateCitizen(ctx, citizenBClaims, spoofCitizen); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden when creating citizen under another ManagedByUserID, got: %v", err)
	}

	cA := &models.Citizen{
		ManagedByUserID: citizenAClaims.UserID,
		FullName:        "Citizen Alpha",
		StateCode:       "MP",
		PreferredLang:   "en-IN",
	}
	if err := st.CreateCitizen(ctx, citizenAClaims, cA); err != nil {
		t.Fatalf("create citizen A: %v", err)
	}

	cCSC := &models.Citizen{
		ManagedByUserID: cscAClaims.UserID,
		FullName:        "CSC Client One",
		StateCode:       "MP",
		PreferredLang:   "hi-IN",
	}
	if err := st.CreateCitizen(ctx, cscAClaims, cCSC); err != nil {
		t.Fatalf("create CSC citizen: %v", err)
	}

	// Attempt ownership takeover via UpdateCitizen by Citizen A / B -> must be blocked or remain unchanged.
	if err := st.UpdateCitizen(ctx, citizenBClaims, cA); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden on cross-tenant UpdateCitizen, got: %v", err)
	}
	hijackCopy := *cA
	hijackCopy.ManagedByUserID = citizenBClaims.UserID
	if err := st.UpdateCitizen(ctx, citizenAClaims, &hijackCopy); err != nil {
		t.Fatalf("UpdateCitizen self edit unexpected error: %v", err)
	}
	if gotAfter, err := st.GetCitizen(ctx, citizenBClaims, cA.ID); !errors.Is(err, store.ErrForbidden) || gotAfter != nil {
		t.Fatalf("citizen ownership hijack succeeded or leaked! err=%v", err)
	}

	// 2. Documents: Citizen A creates docA; Citizen B & CSC B cannot create/read/update/delete it.
	docA := &models.CitizenDocument{
		CitizenID:        cA.ID,
		DocType:          "aadhaar",
		OriginalFilename: "aadhaar.png",
		MimeType:         "image/png",
		StoragePath:      "a/doc.png",
		OCRStatus:        "completed",
		ImageQuality:     "good",
		ExtractedData:    map[string]any{"full_name": "Citizen Alpha"},
	}
	if err := st.CreateDocument(ctx, citizenBClaims, docA); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden creating doc on Citizen A using Citizen B claims, got: %v", err)
	}
	if err := st.CreateDocument(ctx, citizenAClaims, docA); err != nil {
		t.Fatalf("CreateDocument by owner failed: %v", err)
	}
	if _, err := st.ListDocumentsByCitizen(ctx, citizenBClaims, cA.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden on ListDocumentsByCitizen cross-tenant, got: %v", err)
	}
	if _, err := st.GetDocument(ctx, citizenBClaims, docA.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden on GetDocument cross-tenant, got: %v", err)
	}
	docTamper := *docA
	docTamper.IsVerifiedByUser = true
	if err := st.UpdateDocument(ctx, citizenBClaims, &docTamper); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden on UpdateDocument cross-tenant, got: %v", err)
	}
	if err := st.UpdateDocument(ctx, cscAClaims, &docTamper); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden when unrelated CSC operator updates Citizen A's document, got: %v", err)
	}
	if err := st.DeleteDocument(ctx, citizenBClaims, docA.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden on DeleteDocument cross-tenant, got: %v", err)
	}

	// 3. Conversations & Turns: Citizen A creates convA + turnA; Citizen B & CSC B cannot access/mutate/append/read turns.
	convA := &models.Conversation{
		CitizenID:         cA.ID,
		InitiatedByUserID: citizenAClaims.UserID,
		Status:            "active",
		CollectedAnswers:  map[string]any{"secret_answer": "citizen_a_only"},
	}
	if err := st.CreateConversation(ctx, citizenBClaims, convA); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden creating conversation for Citizen A as B, got: %v", err)
	}
	if err := st.CreateConversation(ctx, citizenAClaims, convA); err != nil {
		t.Fatalf("CreateConversation owner failed: %v", err)
	}
	if _, err := st.GetConversation(ctx, citizenBClaims, convA.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden on GetConversation cross-tenant, got: %v", err)
	}
	convTamper := *convA
	convTamper.Status = "completed"
	if err := st.UpdateConversation(ctx, citizenBClaims, &convTamper); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden on UpdateConversation cross-tenant, got: %v", err)
	}
	if err := st.AppendTurn(ctx, citizenBClaims, &models.ConversationTurn{
		ConversationID: convA.ID,
		Role:           "user",
		Transcript:     "injected turn by Citizen B",
		Language:       "en-IN",
	}); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden on AppendTurn cross-tenant, got: %v", err)
	}
	if err := st.AppendTurn(ctx, citizenAClaims, &models.ConversationTurn{
		ConversationID: convA.ID,
		Role:           "user",
		Transcript:     "private question by Citizen A",
		Language:       "en-IN",
	}); err != nil {
		t.Fatalf("AppendTurn owner failed: %v", err)
	}
	if _, err := st.ListTurns(ctx, citizenBClaims, convA.ID, 10); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden on ListTurns cross-tenant, got: %v", err)
	}

	// 4. Applications: Citizen A creates appA; Citizen B & CSC B cannot create/read/update.
	appA := &models.Application{
		CitizenID:       cA.ID,
		SchemeID:        scheme.ID,
		SchemeSlug:      scheme.Slug,
		CreatedByUserID: citizenAClaims.UserID,
		FormData:        map[string]any{"applicant_name": "Citizen Alpha"},
		RiskLevel:       "LOW",
		Status:          "ready",
	}
	if err := st.CreateApplication(ctx, citizenBClaims, appA); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden creating app for Citizen A as B, got: %v", err)
	}
	if err := st.CreateApplication(ctx, citizenAClaims, appA); err != nil {
		t.Fatalf("CreateApplication owner failed: %v", err)
	}
	if _, err := st.GetApplication(ctx, citizenBClaims, appA.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden on GetApplication cross-tenant, got: %v", err)
	}
	appTamper := *appA
	appTamper.Status = "submitted"
	if err := st.UpdateApplication(ctx, citizenBClaims, &appTamper); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden on UpdateApplication cross-tenant, got: %v", err)
	}
	if err := st.UpdateApplication(ctx, cscAClaims, &appTamper); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden when unrelated CSC operator mutates Citizen A's app, got: %v", err)
	}

	// 5. CSC Operator B cannot access CSC Operator A's citizen.
	if _, err := st.GetCitizen(ctx, cscBClaims, cCSC.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden when CSC Operator B reads Operator A's citizen, got: %v", err)
	}

	// 6. Admin can legitimately inspect/list across tenants.
	allApps, err := st.ListApplications(ctx, adminClaims, "", "")
	if err != nil || len(allApps) == 0 {
		t.Fatalf("expected admin ListApplications to succeed, err=%v len=%d", err, len(allApps))
	}
	if gotDoc, err := st.GetDocument(ctx, adminClaims, docA.ID); err != nil || gotDoc.ID != docA.ID {
		t.Fatalf("expected admin GetDocument to succeed, err=%v", err)
	}
	if turns, err := st.ListTurns(ctx, adminClaims, convA.ID, 5); err != nil || len(turns) != 1 {
		t.Fatalf("expected admin ListTurns to succeed, err=%v len=%d", err, len(turns))
	}

	// 7. Data deletion & cascade: Citizen B cannot delete Citizen A; owner CAN delete with full cascade.
	if err := st.DeleteCitizen(ctx, citizenBClaims, cA.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden on cross-tenant DeleteCitizen, got: %v", err)
	}
	if err := st.DeleteCitizen(ctx, cscBClaims, cCSC.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("expected ErrForbidden when CSC Operator B deletes Operator A's citizen, got: %v", err)
	}
	if err := st.DeleteCitizen(ctx, citizenAClaims, cA.ID); err != nil {
		t.Fatalf("DeleteCitizen owner failed: %v", err)
	}
	if _, err := st.GetCitizen(ctx, citizenAClaims, cA.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after DeleteCitizen, got: %v", err)
	}
	if _, err := st.GetDocument(ctx, adminClaims, docA.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected document cascade deletion after DeleteCitizen, got: %v", err)
	}
	if _, err := st.GetApplication(ctx, adminClaims, appA.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected application cascade deletion after DeleteCitizen, got: %v", err)
	}
}

func TestMemoryStoreEnforcesStrictTenantIsolationOnAllReadsAndMutations(t *testing.T) {
	mem := store.NewMemoryStore()
	runStoreTenantIsolationContract(t, mem)
}

func TestPostgresStoreTenantIsolationLiveDB(t *testing.T) {
	dbURL := strings.TrimSpace(os.Getenv("SUPABASE_DATABASE_URL"))
	if dbURL == "" {
		t.Skip("SUPABASE_DATABASE_URL not configured; skipping live PostgresStore SQL & RLS execution test")
	}
	pg, err := store.NewPostgresStore(context.Background(), dbURL)
	if err != nil {
		t.Fatalf("NewPostgresStore failed: %v", err)
	}
	defer pg.Close()
	runStoreTenantIsolationContract(t, pg)
}
