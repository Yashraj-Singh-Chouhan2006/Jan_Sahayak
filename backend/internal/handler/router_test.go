package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/agent"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/handler"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/rag"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/storage"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
	"github.com/golang-jwt/jwt/v5"
)

func setupTestRouter(t *testing.T, jwtSecret string, demoMode bool) http.Handler {
	t.Helper()
	ctx := context.Background()
	ai := gemini.NewDemoFallbackClient(1536)
	mem := store.NewMemoryStore()
	if _, _, err := rag.IngestSchemesDir(ctx, filepath.Join("..", "..", "data", "schemes"), ai, mem); err != nil {
		t.Fatalf("ingest schemes: %v", err)
	}
	retriever := rag.NewRetriever(ai, mem)
	orch := agent.NewOrchestrator(mem, ai, retriever)
	return handler.NewRouter(handler.Dependencies{
		Store:          mem,
		AI:             ai,
		Storage:        storage.NewMemoryObjectStorage(),
		Retriever:      retriever,
		Orchestrator:   orch,
		AllowedOrigins: []string{"http://localhost:3000"},
		JWTSecret:      jwtSecret,
		DemoMode:       demoMode,
	})
}

func TestJWTEnforcementWhenConfigured(t *testing.T) {
	secret := "test-supabase-jwt-secret-32chars"
	r := setupTestRouter(t, secret, false)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/citizens", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":   "00000000-0000-0000-0000-000000000001",
		"email": "vikram@csc.in",
		"app_metadata": map[string]any{
			"role": "csc_operator",
		},
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	signed, err := tok.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/citizens", nil)
	req2.Header.Set("Authorization", "Bearer "+signed)
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid JWT, got %d (%s)", rec2.Code, rec2.Body.String())
	}
}

func TestVoiceToFormZeroReuploadAndPDFExport(t *testing.T) {
	r := setupTestRouter(t, "", true)

	hReq := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	hRec := httptest.NewRecorder()
	r.ServeHTTP(hRec, hReq)
	if hRec.Code != http.StatusOK {
		t.Fatalf("healthz expected 200, got %d", hRec.Code)
	}

	turn1Body, _ := json.Marshal(models.VoiceTurnRequest{
		CitizenID:  store.DemoRameshCitizenID,
		Transcript: "PM-KISAN ke liye apply kar do",
		Language:   "hi-IN",
	})
	t1Req := httptest.NewRequest(http.MethodPost, "/api/v1/voice/turn", bytes.NewReader(turn1Body))
	t1Req.Header.Set("X-Demo-Role", "citizen")
	t1Rec := httptest.NewRecorder()
	r.ServeHTTP(t1Rec, t1Req)
	if t1Rec.Code != http.StatusOK {
		t.Fatalf("turn 1 expected 200, got %d: %s", t1Rec.Code, t1Rec.Body.String())
	}

	var t1Resp models.VoiceTurnResponse
	if err := json.Unmarshal(t1Rec.Body.Bytes(), &t1Resp); err != nil {
		t.Fatalf("unmarshal turn1: %v", err)
	}
	if len(t1Resp.MatchedSchemes) == 0 || len(t1Resp.MatchedSchemes[0].SatisfiedDocsFromVault) < 3 {
		t.Fatalf("expected >= 3 satisfied docs from Ramesh's pre-uploaded vault, got %+v", t1Resp.MatchedSchemes)
	}
	if len(t1Resp.FollowUpQuestions) != 1 {
		t.Fatalf("expected exactly 1 follow-up question, got %d", len(t1Resp.FollowUpQuestions))
	}

	turn2Body, _ := json.Marshal(models.VoiceTurnRequest{
		CitizenID:      store.DemoRameshCitizenID,
		ConversationID: t1Resp.ConversationID,
		Transcript:     "Nahi, koi sarkari naukri ya tax payer nahi hai",
		Language:       "hi-IN",
	})
	t2Req := httptest.NewRequest(http.MethodPost, "/api/v1/voice/turn", bytes.NewReader(turn2Body))
	t2Req.Header.Set("X-Demo-Role", "citizen")
	t2Rec := httptest.NewRecorder()
	r.ServeHTTP(t2Rec, t2Req)
	if t2Rec.Code != http.StatusOK {
		t.Fatalf("turn 2 expected 200, got %d: %s", t2Rec.Code, t2Rec.Body.String())
	}

	var t2Resp models.VoiceTurnResponse
	if err := json.Unmarshal(t2Rec.Body.Bytes(), &t2Resp); err != nil {
		t.Fatalf("unmarshal turn2: %v", err)
	}
	if t2Resp.ApplicationDraft == nil {
		t.Fatalf("expected non-nil auto-filled ApplicationDraft after follow-up answer")
	}
	if t2Resp.ApplicationDraft.Status != "ready" {
		t.Fatalf("expected draft status 'ready', got %q (missing=%v, risks=%+v)",
			t2Resp.ApplicationDraft.Status, t2Resp.ApplicationDraft.MissingRequiredFields, t2Resp.ApplicationDraft.RejectionRisks)
	}
	if t2Resp.ApplicationDraft.FormData["khasra_number"] != "142/2" {
		t.Fatalf("expected auto-filled khasra_number 142/2 from vault, got %v", t2Resp.ApplicationDraft.FormData["khasra_number"])
	}

	appID := t2Resp.ApplicationDraft.ID
	subReq := httptest.NewRequest(http.MethodPost, "/api/v1/applications/"+appID+"/submit", bytes.NewBufferString(`{}`))
	subReq.Header.Set("X-Demo-Role", "citizen")
	subRec := httptest.NewRecorder()
	r.ServeHTTP(subRec, subReq)
	if subRec.Code != http.StatusOK {
		t.Fatalf("submit expected 200, got %d: %s", subRec.Code, subRec.Body.String())
	}

	pdfReq := httptest.NewRequest(http.MethodGet, "/api/v1/applications/"+appID+"/pdf", nil)
	pdfReq.Header.Set("X-Demo-Role", "citizen")
	pdfRec := httptest.NewRecorder()
	r.ServeHTTP(pdfRec, pdfReq)
	if pdfRec.Code != http.StatusOK {
		t.Fatalf("pdf expected 200, got %d", pdfRec.Code)
	}
	if !strings.HasPrefix(pdfRec.Body.String(), "%PDF-") {
		t.Fatalf("expected valid PDF header %%PDF-, got %q", pdfRec.Body.String()[:min(16, pdfRec.Body.Len())])
	}
}

func TestOutOfBoundsDoesNotRepeatPreviousSchemeAndThoughtfulQA(t *testing.T) {
	r := setupTestRouter(t, "", true)

	// Turn 1: Start a conversation about PM-KISAN
	b1, _ := json.Marshal(models.VoiceTurnRequest{
		CitizenID:  store.DemoRameshCitizenID,
		Transcript: "PM-KISAN ke liye apply kar do",
		Language:   "en-IN",
	})
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/voice/turn", bytes.NewReader(b1))
	req1.Header.Set("X-Demo-Role", "citizen")
	rec1 := httptest.NewRecorder()
	r.ServeHTTP(rec1, req1)
	var r1 models.VoiceTurnResponse
	_ = json.Unmarshal(rec1.Body.Bytes(), &r1)

	// Turn 2: Ask something completely out-of-bounds in the SAME conversation!
	// Must return OUT_OF_SCOPE and NOT repeat PM-KISAN!
	b2, _ := json.Marshal(models.VoiceTurnRequest{
		CitizenID:      store.DemoRameshCitizenID,
		ConversationID: r1.ConversationID,
		Transcript:     "What is the weather in Bhopal and who won the cricket match?",
		Language:       "en-IN",
	})
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/voice/turn", bytes.NewReader(b2))
	req2.Header.Set("X-Demo-Role", "citizen")
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("out of bounds turn expected 200, got %d", rec2.Code)
	}
	var r2 models.VoiceTurnResponse
	_ = json.Unmarshal(rec2.Body.Bytes(), &r2)
	if r2.Intent != "OUT_OF_SCOPE" {
		t.Fatalf("expected intent OUT_OF_SCOPE, got %q (reply=%q)", r2.Intent, r2.ReplyLocalized)
	}
	if len(r2.MatchedSchemes) != 0 || r2.ApplicationDraft != nil {
		t.Fatalf("out-of-bounds response must not attach previous scheme or draft: %+v", r2)
	}

	// Turn 3: Specific RAG analytical question ("Who is excluded from PM-KISAN?")
	b3, _ := json.Marshal(models.VoiceTurnRequest{
		CitizenID:      store.DemoRameshCitizenID,
		ConversationID: r1.ConversationID,
		Transcript:     "Who is excluded from PM-KISAN?",
		Language:       "en-IN",
	})
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/voice/turn", bytes.NewReader(b3))
	req3.Header.Set("X-Demo-Role", "citizen")
	rec3 := httptest.NewRecorder()
	r.ServeHTTP(rec3, req3)
	var r3 models.VoiceTurnResponse
	_ = json.Unmarshal(rec3.Body.Bytes(), &r3)
	if r3.Intent != "QA_RAG" {
		t.Fatalf("expected intent QA_RAG, got %q", r3.Intent)
	}
	lowReply := strings.ToLower(r3.ReplyLocalized)
	if !strings.Contains(lowReply, "institutional") && !strings.Contains(lowReply, "income tax") && !strings.Contains(lowReply, "pension") {
		t.Fatalf("expected thoughtful chunk-grounded exclusion details, got: %q", r3.ReplyLocalized)
	}
}

func TestCSCDashboardAndConcurrentBatchUpload(t *testing.T) {
	r := setupTestRouter(t, "", true)

	dashReq := httptest.NewRequest(http.MethodGet, "/api/v1/csc/dashboard", nil)
	dashReq.Header.Set("X-Demo-Role", "csc_operator")
	dashRec := httptest.NewRecorder()
	r.ServeHTTP(dashRec, dashReq)
	if dashRec.Code != http.StatusOK {
		t.Fatalf("csc dashboard expected 200, got %d: %s", dashRec.Code, dashRec.Body.String())
	}

	var dash models.CSCDashboardResponse
	if err := json.Unmarshal(dashRec.Body.Bytes(), &dash); err != nil {
		t.Fatalf("unmarshal dashboard: %v", err)
	}
	if dash.KPIs.TotalCitizens < 3 || dash.KPIs.HighRiskAlertsCaught < 2 {
		t.Fatalf("expected >= 3 citizens and >= 2 risk alerts caught, got %+v", dash.KPIs)
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("citizen_id", store.DemoRameshCitizenID)
	_ = mw.WriteField("auto_verify", "true")

	for _, fname := range []string{"ration_card.txt", "caste_cert.txt"} {
		part, err := mw.CreateFormFile("files", fname)
		if err != nil {
			t.Fatalf("create form file: %v", err)
		}
		_, _ = part.Write([]byte("sample document content for " + fname))
	}
	_ = mw.Close()

	batchReq := httptest.NewRequest(http.MethodPost, "/api/v1/csc/batch-upload", &body)
	batchReq.Header.Set("Content-Type", mw.FormDataContentType())
	batchReq.Header.Set("X-Demo-Role", "csc_operator")
	batchRec := httptest.NewRecorder()
	r.ServeHTTP(batchRec, batchReq)
	if batchRec.Code != http.StatusCreated {
		t.Fatalf("batch upload expected 201, got %d: %s", batchRec.Code, batchRec.Body.String())
	}
}

func TestMultilingualMissingDocPromptAndLineup(t *testing.T) {
	r := setupTestRouter(t, "", true)

	langReq := httptest.NewRequest(http.MethodGet, "/api/v1/languages", nil)
	langRec := httptest.NewRecorder()
	r.ServeHTTP(langRec, langReq)
	if langRec.Code != http.StatusOK || !strings.Contains(langRec.Body.String(), "mr-IN") {
		t.Fatalf("expected languages list including mr-IN, got %d: %s", langRec.Code, langRec.Body.String())
	}

	lineReq := httptest.NewRequest(http.MethodGet, "/api/v1/citizens/"+store.DemoRameshCitizenID+"/lineup", nil)
	lineReq.Header.Set("X-Demo-Role", "citizen")
	lineRec := httptest.NewRecorder()
	r.ServeHTTP(lineRec, lineReq)
	if lineRec.Code != http.StatusOK || !strings.Contains(lineRec.Body.String(), "samagra_id") {
		t.Fatalf("expected citizen lineup including samagra_id, got %d: %s", lineRec.Code, lineRec.Body.String())
	}

	body1, _ := json.Marshal(models.VoiceTurnRequest{
		CitizenID:  store.DemoRameshCitizenID,
		Transcript: "मला आयुष्मान भारत योजनेसाठी अर्ज करायचा आहे",
		Language:   "mr-IN",
		Answers:    map[string]any{"family_member_count": 4},
	})
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/voice/turn", bytes.NewReader(body1))
	req1.Header.Set("X-Demo-Role", "citizen")
	rec1 := httptest.NewRecorder()
	r.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("turn expected 200, got %d: %s", rec1.Code, rec1.Body.String())
	}

	var resp1 models.VoiceTurnResponse
	if err := json.Unmarshal(rec1.Body.Bytes(), &resp1); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp1.Language != "mr-IN" || resp1.ReplyLocalized == "" {
		t.Fatalf("expected localized mr-IN reply, got lang=%q reply=%q", resp1.Language, resp1.ReplyLocalized)
	}
	if len(resp1.MissingDocumentPrompts) == 0 || resp1.MissingDocumentPrompts[0].DocType != "ration_card" {
		t.Fatalf("expected missing_document_prompts for ration_card, got %+v", resp1.MissingDocumentPrompts)
	}

	var upBody bytes.Buffer
	mw := multipart.NewWriter(&upBody)
	_ = mw.WriteField("doc_type_hint", "ration_card")
	_ = mw.WriteField("auto_verify", "true")
	part, _ := mw.CreateFormFile("file", "ramesh_ration.txt")
	_, _ = part.Write([]byte("Ration Card No: MP-SEH-991122\nName: Ramesh Patel"))
	_ = mw.Close()

	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/citizens/"+store.DemoRameshCitizenID+"/documents", &upBody)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.Header.Set("X-Demo-Role", "citizen")
	upRec := httptest.NewRecorder()
	r.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("upload expected 201, got %d: %s", upRec.Code, upRec.Body.String())
	}

	body2, _ := json.Marshal(models.VoiceTurnRequest{
		CitizenID:      store.DemoRameshCitizenID,
		ConversationID: resp1.ConversationID,
		Transcript:     "I uploaded ration card, apply now",
		Language:       "mr-IN",
	})
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/voice/turn", bytes.NewReader(body2))
	req2.Header.Set("X-Demo-Role", "citizen")
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("turn2 expected 200, got %d", rec2.Code)
	}
	var resp2 models.VoiceTurnResponse
	_ = json.Unmarshal(rec2.Body.Bytes(), &resp2)
	if len(resp2.MissingDocumentPrompts) != 0 {
		t.Fatalf("expected 0 missing doc prompts after uploading ration_card, got %+v", resp2.MissingDocumentPrompts)
	}
	if resp2.ApplicationDraft == nil || resp2.ApplicationDraft.Status != "ready" {
		t.Fatalf("expected ready ApplicationDraft after uploading missing ration_card, got %+v", resp2.ApplicationDraft)
	}
}
