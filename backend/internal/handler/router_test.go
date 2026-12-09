package handler_test

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/json"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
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

func TestHindiOBCScholarshipAndAdversarialOutOfBoundsWithMyScheme(t *testing.T) {
	mySchemePath := rag.ResolveMySchemeDatasetPath()
	if mySchemePath == "" {
		t.Skip("MyScheme dataset not present")
	}
	ctx := context.Background()
	ai := gemini.NewDemoFallbackClient(1536)
	mem := store.NewMemoryStore()
	if _, _, err := rag.IngestFullKnowledgeBase(ctx, filepath.Join("..", "..", "data", "schemes"), mySchemePath, ai, mem, 0); err != nil {
		t.Fatalf("ingest full kb: %v", err)
	}
	retriever := rag.NewRetriever(ai, mem)
	orch := agent.NewOrchestrator(mem, ai, retriever)
	r := handler.NewRouter(handler.Dependencies{
		Store:          mem,
		AI:             ai,
		Storage:        storage.NewMemoryObjectStorage(),
		Retriever:      retriever,
		Orchestrator:   orch,
		AllowedOrigins: []string{"http://localhost:3000"},
		DemoMode:       true,
	})

	// 1. Exact Hindi query from user screenshot: "ओबीसी स्कॉलरशिप का फॉर्म भर दो"
	obcBody, _ := json.Marshal(models.VoiceTurnRequest{
		CitizenID:  store.DemoRameshCitizenID,
		Transcript: "ओबीसी स्कॉलरशिप का फॉर्म भर दो",
		Language:   "hi-IN",
	})
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/voice/turn", bytes.NewReader(obcBody))
	req1.Header.Set("X-Demo-Role", "citizen")
	rec1 := httptest.NewRecorder()
	r.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec1.Code)
	}
	var resp1 models.VoiceTurnResponse
	_ = json.Unmarshal(rec1.Body.Bytes(), &resp1)

	if len(resp1.MatchedSchemes) == 0 {
		t.Fatalf("expected OBC scholarship match, got 0 schemes (intent=%q, reply=%q)", resp1.Intent, resp1.ReplyLocalized)
	}
	topName := strings.ToLower(resp1.MatchedSchemes[0].NameEn + " " + resp1.MatchedSchemes[0].Slug)
	if strings.Contains(topName, "ladli") {
		t.Fatalf("BUG reproduced: matched ladli-behna instead of OBC scholarship! got %+v", resp1.MatchedSchemes[0])
	}
	if !strings.Contains(topName, "obc") && !strings.Contains(topName, "scholarship") && !strings.Contains(topName, "pms") {
		t.Fatalf("expected an OBC scholarship scheme, got %q (%q)", resp1.MatchedSchemes[0].NameEn, resp1.MatchedSchemes[0].Slug)
	}
	if len(resp1.MissingDocumentPrompts) == 0 {
		t.Fatalf("expected missing doc prompt (e.g. caste_certificate) for Ramesh on OBC scholarship")
	}

	// 2. Adversarial out-of-bounds queries (including MP city name "Bhopal" & random Hindi chatter!)
	for _, oobQuery := range []string{
		"Tell me a joke about cats",
		"Who is Virat Kohli?",
		"Bhopal mein aaj dhoop kaisi hai",
		"अरे भाई आज खाना क्या खाएं",
	} {
		oobBody, _ := json.Marshal(models.VoiceTurnRequest{
			CitizenID:      store.DemoRameshCitizenID,
			ConversationID: resp1.ConversationID,
			Transcript:     oobQuery,
			Language:       "hi-IN",
		})
		reqOOB := httptest.NewRequest(http.MethodPost, "/api/v1/voice/turn", bytes.NewReader(oobBody))
		reqOOB.Header.Set("X-Demo-Role", "citizen")
		recOOB := httptest.NewRecorder()
		r.ServeHTTP(recOOB, reqOOB)
		var respOOB models.VoiceTurnResponse
		_ = json.Unmarshal(recOOB.Body.Bytes(), &respOOB)
		if respOOB.Intent != "OUT_OF_SCOPE" || len(respOOB.MatchedSchemes) != 0 {
			t.Fatalf("query %q expected OUT_OF_SCOPE with 0 matched schemes, got intent=%q matched=%+v",
				oobQuery, respOOB.Intent, respOOB.MatchedSchemes)
		}
	}
}

func TestRootLandingAndOTPAuthorizedSessionFlow(t *testing.T) {
	r := setupTestRouter(t, "", true)

	// 1. Root endpoint returns 200 HTML for browsers and 200 JSON for API clients (never 404).
	htmlReq := httptest.NewRequest(http.MethodGet, "/", nil)
	htmlReq.Header.Set("Accept", "text/html")
	htmlRec := httptest.NewRecorder()
	r.ServeHTTP(htmlRec, htmlReq)
	if htmlRec.Code != http.StatusOK || !strings.Contains(htmlRec.Body.String(), "JanSahayak Backend API Server") {
		t.Fatalf("expected 200 HTML landing page on GET /, got %d: %s", htmlRec.Code, htmlRec.Body.String())
	}

	jsonReq := httptest.NewRequest(http.MethodGet, "/", nil)
	jsonReq.Header.Set("Accept", "application/json")
	jsonRec := httptest.NewRecorder()
	r.ServeHTTP(jsonRec, jsonReq)
	if jsonRec.Code != http.StatusOK || !strings.Contains(jsonRec.Body.String(), "jansahayak-api") {
		t.Fatalf("expected 200 JSON info on GET /, got %d", jsonRec.Code)
	}

	// 2. Unauthenticated request without Bearer or X-Demo-Role must be blocked with 401.
	unauthReq := httptest.NewRequest(http.MethodGet, "/api/v1/citizens", nil)
	unauthRec := httptest.NewRecorder()
	r.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token or demo role, got %d", unauthRec.Code)
	}

	// 3. Invalid Bearer token must fail with 401 even in demo mode.
	badTokReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	badTokReq.Header.Set("Authorization", "Bearer invalid.jwt.token")
	badTokReq.Header.Set("X-Demo-Role", "citizen")
	badTokRec := httptest.NewRecorder()
	r.ServeHTTP(badTokRec, badTokReq)
	if badTokRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on invalid bearer token even with X-Demo-Role, got %d", badTokRec.Code)
	}

	// 4. Send OTP for a brand-new phone number -> receive challenge_id and dev_otp.
	sendBody := bytes.NewBufferString(`{"phone":"9876501234","role":"citizen"}`)
	sendReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/otp/send", sendBody)
	sendRec := httptest.NewRecorder()
	r.ServeHTTP(sendRec, sendReq)
	if sendRec.Code != http.StatusOK {
		t.Fatalf("otp/send expected 200, got %d: %s", sendRec.Code, sendRec.Body.String())
	}
	var sendResp struct {
		ChallengeID string `json:"challenge_id"`
		Phone       string `json:"phone"`
		DevOTP      string `json:"dev_otp"`
	}
	if err := json.Unmarshal(sendRec.Body.Bytes(), &sendResp); err != nil {
		t.Fatalf("unmarshal sendResp: %v", err)
	}
	if sendResp.ChallengeID == "" || len(sendResp.DevOTP) != 6 || sendResp.Phone != "+919876501234" {
		t.Fatalf("unexpected sendResp: %+v", sendResp)
	}

	// 5. Wrong OTP rejected cleanly.
	wrongVerifyBody, _ := json.Marshal(map[string]string{
		"challenge_id": sendResp.ChallengeID,
		"phone":        "9876501234",
		"otp":          "000000",
	})
	if sendResp.DevOTP == "000000" {
		wrongVerifyBody, _ = json.Marshal(map[string]string{
			"challenge_id": sendResp.ChallengeID,
			"phone":        "9876501234",
			"otp":          "111111",
		})
	}
	wrongReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/otp/verify", bytes.NewReader(wrongVerifyBody))
	wrongRec := httptest.NewRecorder()
	r.ServeHTTP(wrongRec, wrongReq)
	if wrongRec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong OTP expected 401, got %d", wrongRec.Code)
	}

	// 6. Correct OTP issues signed Bearer JWT + auto-created persistent citizen.
	okVerifyBody, _ := json.Marshal(map[string]string{
		"challenge_id": sendResp.ChallengeID,
		"phone":        "9876501234",
		"otp":          sendResp.DevOTP,
		"full_name":    "Asha Verma",
	})
	okReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/otp/verify", bytes.NewReader(okVerifyBody))
	okRec := httptest.NewRecorder()
	r.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("otp/verify expected 200, got %d: %s", okRec.Code, okRec.Body.String())
	}
	var verifyResp struct {
		AccessToken string                 `json:"access_token"`
		Citizen     *models.CitizenSummary `json:"citizen"`
	}
	if err := json.Unmarshal(okRec.Body.Bytes(), &verifyResp); err != nil {
		t.Fatalf("unmarshal verifyResp: %v", err)
	}
	if verifyResp.AccessToken == "" || verifyResp.Citizen == nil || verifyResp.Citizen.FullName != "Asha Verma" {
		t.Fatalf("unexpected verifyResp: %+v", verifyResp)
	}

	// 7. GET /api/v1/auth/me works with the issued JWT Bearer token.
	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+verifyResp.AccessToken)
	meRec := httptest.NewRecorder()
	r.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK || !strings.Contains(meRec.Body.String(), "Asha Verma") {
		t.Fatalf("auth/me expected 200 with citizen Asha Verma, got %d: %s", meRec.Code, meRec.Body.String())
	}

	// 8. Upload document using friend's short doc_type alias ("caste" -> "caste_certificate") using Bearer JWT!
	var upBody bytes.Buffer
	mw := multipart.NewWriter(&upBody)
	_ = mw.WriteField("doc_type_hint", "caste")
	_ = mw.WriteField("auto_verify", "true")
	part, _ := mw.CreateFormFile("file", "asha_caste_cert.txt")
	_, _ = part.Write([]byte("Caste Certificate OBC\nName: Asha Verma\nAnnual Income: 95000"))
	_ = mw.Close()

	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/citizens/"+verifyResp.Citizen.ID+"/documents", &upBody)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.Header.Set("Authorization", "Bearer "+verifyResp.AccessToken)
	upRec := httptest.NewRecorder()
	r.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("alias doc upload expected 201, got %d: %s", upRec.Code, upRec.Body.String())
	}
	if !strings.Contains(upRec.Body.String(), `"doc_type":"caste_certificate"`) {
		t.Fatalf("expected alias 'caste' normalized to 'caste_certificate', got: %s", upRec.Body.String())
	}
}

func TestNuancedAndConfusingFollowUpClarification(t *testing.T) {
	r := setupTestRouter(t, "", true)

	// Turn 1: Initiate PM-KISAN -> AI asks the follow-up about govt employee / taxpayer.
	b1, _ := json.Marshal(models.VoiceTurnRequest{
		CitizenID:  store.DemoRameshCitizenID,
		Transcript: "Apply for PM-KISAN",
		Language:   "en-IN",
	})
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/voice/turn", bytes.NewReader(b1))
	req1.Header.Set("X-Demo-Role", "citizen")
	rec1 := httptest.NewRecorder()
	r.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("turn 1 failed: %d", rec1.Code)
	}
	var resp1 models.VoiceTurnResponse
	_ = json.Unmarshal(rec1.Body.Bytes(), &resp1)

	// Turn 2: Confusing / nuanced long answer (>9 words, mentioning Group D peon + uncle!).
	// Backend must NOT lose context, NOT force wrong Yes/No autofill, and must clarify cleanly.
	b2, _ := json.Marshal(models.VoiceTurnRequest{
		CitizenID:      store.DemoRameshCitizenID,
		ConversationID: resp1.ConversationID,
		Transcript:     "Wait my younger brother works as a Group D peon and my uncle has a job, does that disqualify us?",
		Language:       "en-IN",
	})
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/voice/turn", bytes.NewReader(b2))
	req2.Header.Set("X-Demo-Role", "citizen")
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("turn 2 failed: %d", rec2.Code)
	}
	var resp2 models.VoiceTurnResponse
	_ = json.Unmarshal(rec2.Body.Bytes(), &resp2)

	if resp2.Intent != "FOLLOWUP_ANSWER" {
		t.Fatalf("expected FOLLOWUP_ANSWER clarification, got %q (reply=%q)", resp2.Intent, resp2.ReplyLocalized)
	}
	if resp2.ApplicationDraft != nil {
		t.Fatalf("should NOT prematurely autofill before clarifying ambiguous/nuanced answer")
	}
	if !strings.Contains(strings.ToLower(resp2.ReplyLocalized), "group d") && !strings.Contains(strings.ToLower(resp2.ReplyLocalized), "exempt") {
		t.Fatalf("expected Group D exemption explanation, got: %q", resp2.ReplyLocalized)
	}
}

func TestSecurityFileSignatureValidationAndSubmissionHonesty(t *testing.T) {
	r := setupTestRouter(t, "", true)

	uploadBytes := func(filename string, payload []byte) *httptest.ResponseRecorder {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("doc_type_hint", "aadhaar")
		_ = mw.WriteField("auto_verify", "true")
		part, err := mw.CreateFormFile("file", filename)
		if err != nil {
			t.Fatalf("CreateFormFile: %v", err)
		}
		_, _ = part.Write(payload)
		_ = mw.Close()

		req := httptest.NewRequest(http.MethodPost, "/api/v1/citizens/"+store.DemoRameshCitizenID+"/documents", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("X-Demo-Role", "citizen")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	// 1. Spoofed .jpg containing HTML/JS script must be rejected with 400 UNSUPPORTED_FILE_TYPE.
	htmlSpoof := uploadBytes("evil_aadhaar.jpg", []byte("<html><script>alert(1)</script></html>"))
	if htmlSpoof.Code != http.StatusBadRequest || !strings.Contains(htmlSpoof.Body.String(), "UNSUPPORTED_FILE_TYPE") {
		t.Fatalf("expected 400 UNSUPPORTED_FILE_TYPE for HTML-in-JPG spoof, got %d: %s", htmlSpoof.Code, htmlSpoof.Body.String())
	}

	// 2. Spoofed .pdf containing Windows MZ header / plain text must be rejected with 400.
	exeSpoof := uploadBytes("fake.pdf", []byte("MZ\x90\x00this is not a pdf"))
	if exeSpoof.Code != http.StatusBadRequest || !strings.Contains(exeSpoof.Body.String(), "UNSUPPORTED_FILE_TYPE") {
		t.Fatalf("expected 400 UNSUPPORTED_FILE_TYPE for MZ-in-PDF spoof, got %d: %s", exeSpoof.Code, exeSpoof.Body.String())
	}

	// 3. Valid PNG magic bytes must be accepted cleanly.
	minimalPNG := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53,
		0xde, 0x00, 0x00, 0x00, 0x0c, 0x49, 0x44, 0x41,
		0x54, 0x08, 0xd7, 0x63, 0xf8, 0xcf, 0xc0, 0x00,
		0x00, 0x03, 0x01, 0x01, 0x00, 0x18, 0xdd, 0x8d,
		0xb0, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e,
		0x44, 0xae, 0x42, 0x60, 0x82,
	}
	okPNG := uploadBytes("clean_scan.png", minimalPNG)
	if okPNG.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for valid PNG, got %d: %s", okPNG.Code, okPNG.Body.String())
	}
	var pngResp struct {
		Document models.CitizenDocument `json:"document"`
	}
	_ = json.Unmarshal(okPNG.Body.Bytes(), &pngResp)
	if pngResp.Document.ImageQuality != "unreadable" || len(pngResp.Document.ExtractedData) != 0 {
		t.Fatalf("expected unreadable + empty extracted_data for blank PNG offline, got quality=%q data=%+v", pngResp.Document.ImageQuality, pngResp.Document.ExtractedData)
	}
	// Clean up unreadable PNG before verifying Ramesh's clean LOW-risk local packet submission.
	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/documents/"+pngResp.Document.ID, nil)
	delReq.Header.Set("X-Demo-Role", "citizen")
	delRec := httptest.NewRecorder()
	r.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("cleanup delete failed: %d", delRec.Code)
	}

	// 4. Autofill -> malformed submit JSON rejected (400) -> valid submit returns honest local_packet_prepared + PDF notice.
	afBody, _ := json.Marshal(map[string]any{
		"citizen_id":  store.DemoRameshCitizenID,
		"scheme_slug": "pm-kisan",
		"extra_answers": map[string]any{
			"family_govt_employee_or_taxpayer": false,
		},
	})
	afReq := httptest.NewRequest(http.MethodPost, "/api/v1/applications/autofill", bytes.NewReader(afBody))
	afReq.Header.Set("X-Demo-Role", "citizen")
	afRec := httptest.NewRecorder()
	r.ServeHTTP(afRec, afReq)
	if afRec.Code != http.StatusOK {
		t.Fatalf("autofill expected 200, got %d: %s", afRec.Code, afRec.Body.String())
	}
	var afResp struct {
		Application models.Application `json:"application"`
	}
	if err := json.Unmarshal(afRec.Body.Bytes(), &afResp); err != nil {
		t.Fatalf("unmarshal autofill: %v", err)
	}

	badSubReq := httptest.NewRequest(http.MethodPost, "/api/v1/applications/"+afResp.Application.ID+"/submit", bytes.NewBufferString(`{invalid-json`))
	badSubReq.Header.Set("X-Demo-Role", "citizen")
	badSubRec := httptest.NewRecorder()
	r.ServeHTTP(badSubRec, badSubReq)
	if badSubRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 INVALID_JSON on malformed submit body, got %d", badSubRec.Code)
	}

	subReq := httptest.NewRequest(http.MethodPost, "/api/v1/applications/"+afResp.Application.ID+"/submit", bytes.NewBufferString(`{}`))
	subReq.Header.Set("X-Demo-Role", "citizen")
	subRec := httptest.NewRecorder()
	r.ServeHTTP(subRec, subReq)
	if subRec.Code != http.StatusOK {
		t.Fatalf("submit expected 200, got %d: %s", subRec.Code, subRec.Body.String())
	}
	var subResp struct {
		Application models.Application `json:"application"`
	}
	_ = json.Unmarshal(subRec.Body.Bytes(), &subResp)
	if subResp.Application.SubmissionMode != "local_packet_prepared" {
		t.Fatalf("expected submission_mode local_packet_prepared, got %q", subResp.Application.SubmissionMode)
	}
	if !strings.Contains(strings.ToLower(subResp.Application.Disclaimer), "not submitted to any official government portal") {
		t.Fatalf("expected honest non-official-portal disclaimer, got %q", subResp.Application.Disclaimer)
	}

	pdfReq := httptest.NewRequest(http.MethodGet, "/api/v1/applications/"+afResp.Application.ID+"/pdf", nil)
	pdfReq.Header.Set("X-Demo-Role", "citizen")
	pdfRec := httptest.NewRecorder()
	r.ServeHTTP(pdfRec, pdfReq)
	if pdfRec.Code != http.StatusOK {
		t.Fatalf("pdf expected 200, got %d", pdfRec.Code)
	}
	rawPDF := pdfRec.Body.Bytes()
	var decompressed strings.Builder
	for idx := 0; ; {
		start := bytes.Index(rawPDF[idx:], []byte("stream\n"))
		if start < 0 {
			break
		}
		streamStart := idx + start + len("stream\n")
		end := bytes.Index(rawPDF[streamStart:], []byte("\nendstream"))
		if end < 0 {
			break
		}
		if zr, err := zlib.NewReader(bytes.NewReader(rawPDF[streamStart : streamStart+end])); err == nil {
			b, _ := io.ReadAll(zr)
			decompressed.Write(b)
			_ = zr.Close()
		}
		idx = streamStart + end + len("\nendstream")
	}
	pdfText := decompressed.String()
	if !strings.Contains(pdfText, "Ready-to-File Application Packet") || !strings.Contains(pdfText, "Locally prepared packet ONLY") {
		t.Fatalf("expected PDF stream to include honest local-packet banner & notice, got stream text len=%d: %q", len(pdfText), pdfText[:min(400, len(pdfText))])
	}
}
func TestPhase3SecurityHardeningControls(t *testing.T) {
	ctx := context.Background()
	ai := gemini.NewDemoFallbackClient(1536)
	mem := store.NewMemoryStore()
	if _, _, err := rag.IngestSchemesDir(ctx, filepath.Join("..", "..", "data", "schemes"), ai, mem); err != nil {
		t.Fatalf("ingest schemes: %v", err)
	}
	rawStorage := storage.NewMemoryObjectStorage()
	encStorage, err := storage.NewEncryptedObjectStorage(rawStorage, "phase3-audit-strong-encryption-key-32")
	if err != nil {
		t.Fatalf("NewEncryptedObjectStorage: %v", err)
	}
	retriever := rag.NewRetriever(ai, mem)
	orch := agent.NewOrchestrator(mem, ai, retriever)
	r := handler.NewRouter(handler.Dependencies{
		Store:          mem,
		AI:             ai,
		Storage:        encStorage,
		Retriever:      retriever,
		Orchestrator:   orch,
		AllowedOrigins: []string{"http://localhost:3000"},
		DemoMode:       true,
	})

	// Capture log output to verify OTP & full phone numbers are NEVER logged.
	var logBuf bytes.Buffer
	oldOut := log.Writer()
	log.SetOutput(&logBuf)
	defer log.SetOutput(oldOut)
	log.SetOutput(io.MultiWriter(&logBuf, os.Stderr))

	issueSession := func(phone, role, fullName string) (string, string) {
		sBody, _ := json.Marshal(map[string]string{"phone": phone, "role": role})
		sReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/otp/send", bytes.NewReader(sBody))
		sReq.RemoteAddr = "198.51.100.10:1234"
		sRec := httptest.NewRecorder()
		r.ServeHTTP(sRec, sReq)
		if sRec.Code != http.StatusOK {
			t.Fatalf("otp/send failed (%s): %d %s", phone, sRec.Code, sRec.Body.String())
		}
		var sr struct {
			ChallengeID string `json:"challenge_id"`
			DevOTP      string `json:"dev_otp"`
		}
		_ = json.Unmarshal(sRec.Body.Bytes(), &sr)

		// Verify raw OTP & raw full phone number did not leak into logs.
		logged := logBuf.String()
		if strings.Contains(logged, sr.DevOTP) {
			t.Fatalf("SECURITY LEAK: raw OTP %q appeared in server logs: %s", sr.DevOTP, logged)
		}
		if strings.Contains(logged, phone) {
			t.Fatalf("SECURITY LEAK: unmasked phone %q appeared in server logs: %s", phone, logged)
		}

		vBody, _ := json.Marshal(map[string]string{
			"challenge_id": sr.ChallengeID,
			"phone":        phone,
			"otp":          sr.DevOTP,
			"role":         role,
			"full_name":    fullName,
		})
		vReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/otp/verify", bytes.NewReader(vBody))
		vRec := httptest.NewRecorder()
		r.ServeHTTP(vRec, vReq)
		if vRec.Code != http.StatusOK {
			t.Fatalf("otp/verify failed: %d %s", vRec.Code, vRec.Body.String())
		}
		var vr struct {
			AccessToken string                `json:"access_token"`
			Citizen     models.CitizenSummary `json:"citizen"`
		}
		_ = json.Unmarshal(vRec.Body.Bytes(), &vr)
		return vr.AccessToken, vr.Citizen.ID
	}

	tokA, cidA := issueSession("9811111111", "citizen", "Kavita Joshi")
	tokB, _ := issueSession("9822222222", "citizen", "Manoj Tiwari")

	// 1. Upload synthetic document as User A -> encrypted at rest & no placeholder "Ramesh Patel" fields.
	var upBody bytes.Buffer
	mw := multipart.NewWriter(&upBody)
	_ = mw.WriteField("doc_type_hint", "aadhaar")
	_ = mw.WriteField("auto_verify", "true")
	part, _ := mw.CreateFormFile("file", "kavita_scan.txt")
	_, _ = part.Write([]byte("SYNTHETIC_DOC_SECRET_TOKEN\nUIDAI Aadhaar\nName: Kavita Joshi\nAadhaar: 1122 3344 5566"))
	_ = mw.Close()

	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/citizens/"+cidA+"/documents", &upBody)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.Header.Set("Authorization", "Bearer "+tokA)
	upRec := httptest.NewRecorder()
	r.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("upload A failed: %d %s", upRec.Code, upRec.Body.String())
	}
	var upResp struct {
		Document models.CitizenDocument `json:"document"`
	}
	_ = json.Unmarshal(upRec.Body.Bytes(), &upResp)
	rawBytes, ok := rawStorage.GetRawBytes(upResp.Document.StoragePath)
	if !ok || !strings.HasPrefix(string(rawBytes), "JSE1") || bytes.Contains(rawBytes, []byte("SYNTHETIC_DOC_SECRET_TOKEN")) {
		t.Fatalf("expected encrypted JSE1 storage envelope without plaintext secret, ok=%v len=%d", ok, len(rawBytes))
	}

	// Upload blank PNG as User A -> verify profile still says Kavita Joshi, never Ramesh Patel!
	minimalPNG := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53,
		0xde, 0x00, 0x00, 0x00, 0x0c, 0x49, 0x44, 0x41,
		0x54, 0x08, 0xd7, 0x63, 0xf8, 0xcf, 0xc0, 0x00,
		0x00, 0x03, 0x01, 0x01, 0x00, 0x18, 0xdd, 0x8d,
		0xb0, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e,
		0x44, 0xae, 0x42, 0x60, 0x82,
	}
	var pngBody bytes.Buffer
	pmw := multipart.NewWriter(&pngBody)
	_ = pmw.WriteField("doc_type_hint", "pan")
	_ = pmw.WriteField("auto_verify", "false")
	pPart, _ := pmw.CreateFormFile("file", "blank.png")
	_, _ = pPart.Write(minimalPNG)
	_ = pmw.Close()
	pngReq := httptest.NewRequest(http.MethodPost, "/api/v1/citizens/"+cidA+"/documents", &pngBody)
	pngReq.Header.Set("Content-Type", pmw.FormDataContentType())
	pngReq.Header.Set("Authorization", "Bearer "+tokA)
	pngRec := httptest.NewRecorder()
	r.ServeHTTP(pngRec, pngReq)
	if pngRec.Code != http.StatusCreated {
		t.Fatalf("blank png upload failed: %d", pngRec.Code)
	}

	getAReq := httptest.NewRequest(http.MethodGet, "/api/v1/citizens/"+cidA, nil)
	getAReq.Header.Set("Authorization", "Bearer "+tokA)
	getARec := httptest.NewRecorder()
	r.ServeHTTP(getARec, getAReq)
	if strings.Contains(getARec.Body.String(), "Ramesh Patel") || strings.Contains(getARec.Body.String(), "ABCDE1234F") {
		t.Fatalf("placeholder OCR leaked into real citizen profile: %s", getARec.Body.String())
	}

	// 2. Unauthorized cross-tenant access by User B to User A's citizen & document MUST fail with 403.
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/citizens/" + cidA, ""},
		{http.MethodGet, "/api/v1/citizens/" + cidA + "/documents", ""},
		{http.MethodPatch, "/api/v1/documents/" + upResp.Document.ID + "/verify", `{"is_verified_by_user":true}`},
		{http.MethodDelete, "/api/v1/documents/" + upResp.Document.ID, ""},
		{http.MethodPost, "/api/v1/applications/autofill", `{"citizen_id":"` + cidA + `","scheme_slug":"pm-kisan"}`},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer "+tokB)
		if tc.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("cross-tenant %s %s expected 403 Forbidden, got %d: %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// 3. Role-escalation attempt during OTP verify MUST be rejected (403 ROLE_MISMATCH).
	escSendBody, _ := json.Marshal(map[string]string{"phone": "9833333333", "role": "citizen"})
	escSendReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/otp/send", bytes.NewReader(escSendBody))
	escSendReq.RemoteAddr = "198.51.100.20:2222"
	escSendRec := httptest.NewRecorder()
	r.ServeHTTP(escSendRec, escSendReq)
	var escChallenge struct {
		ChallengeID string `json:"challenge_id"`
		DevOTP      string `json:"dev_otp"`
	}
	_ = json.Unmarshal(escSendRec.Body.Bytes(), &escChallenge)

	escVerBody, _ := json.Marshal(map[string]string{
		"challenge_id": escChallenge.ChallengeID,
		"phone":        "9833333333",
		"otp":          escChallenge.DevOTP,
		"role":         "csc_operator",
	})
	escVerReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/otp/verify", bytes.NewReader(escVerBody))
	escVerRec := httptest.NewRecorder()
	r.ServeHTTP(escVerRec, escVerReq)
	if escVerRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 ROLE_MISMATCH on escalation, got %d: %s", escVerRec.Code, escVerRec.Body.String())
	}

	// 4. OTP send rate limiting: 5 sends succeed for 9844444444, 6th returns 429 + Retry-After.
	for attempt := 1; attempt <= 6; attempt++ {
		rlBody, _ := json.Marshal(map[string]string{"phone": "9844444444", "role": "citizen"})
		rlReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/otp/send", bytes.NewReader(rlBody))
		rlReq.RemoteAddr = "198.51.100.30:3333"
		rlRec := httptest.NewRecorder()
		r.ServeHTTP(rlRec, rlReq)
		if attempt <= 5 && rlRec.Code != http.StatusOK {
			t.Fatalf("attempt %d expected 200, got %d: %s", attempt, rlRec.Code, rlRec.Body.String())
		}
		if attempt == 6 {
			if rlRec.Code != http.StatusTooManyRequests || rlRec.Header().Get("Retry-After") == "" {
				t.Fatalf("attempt 6 expected 429 with Retry-After, got %d (%s)", rlRec.Code, rlRec.Body.String())
			}
		}
	}
}
func TestAuthorizationIsolationRoleEscalationAndAdminRBAC(t *testing.T) {
	ctx := context.Background()
	jwtSecret := "test-strict-rbac-jwt-secret-minimum-32c"
	ai := gemini.NewDemoFallbackClient(1536)
	mem := store.NewMemoryStore()
	if _, _, err := rag.IngestSchemesDir(ctx, filepath.Join("..", "..", "data", "schemes"), ai, mem); err != nil {
		t.Fatalf("ingest schemes: %v", err)
	}
	retriever := rag.NewRetriever(ai, mem)
	orch := agent.NewOrchestrator(mem, ai, retriever)

	// 1. Router A: DemoMode=true for OTP/demo checks
	rDemo := handler.NewRouter(handler.Dependencies{
		Store:             mem,
		AI:                ai,
		Storage:           storage.NewMemoryObjectStorage(),
		Retriever:         retriever,
		Orchestrator:      orch,
		AllowedOrigins:    []string{"http://localhost:3000"},
		DemoMode:          true,
		CSCOperatorPhones: []string{"9999000011"},
	})

	otpLogin := func(r http.Handler, phone, role, name string) (string, string) {
		sb, _ := json.Marshal(map[string]string{"phone": phone, "role": role})
		sr := httptest.NewRequest(http.MethodPost, "/api/v1/auth/otp/send", bytes.NewReader(sb))
		sr.RemoteAddr = "203.0.113.5:1111"
		sRec := httptest.NewRecorder()
		r.ServeHTTP(sRec, sr)
		if sRec.Code != http.StatusOK {
			t.Fatalf("otp/send %s role=%s failed: %d %s", phone, role, sRec.Code, sRec.Body.String())
		}
		var sRes struct {
			ChallengeID string `json:"challenge_id"`
			DevOTP      string `json:"dev_otp"`
		}
		_ = json.Unmarshal(sRec.Body.Bytes(), &sRes)

		vb, _ := json.Marshal(map[string]string{
			"challenge_id": sRes.ChallengeID,
			"phone":        phone,
			"otp":          sRes.DevOTP,
			"role":         role,
			"full_name":    name,
		})
		vr := httptest.NewRequest(http.MethodPost, "/api/v1/auth/otp/verify", bytes.NewReader(vb))
		vRec := httptest.NewRecorder()
		r.ServeHTTP(vRec, vr)
		if vRec.Code != http.StatusOK {
			t.Fatalf("otp/verify %s role=%s failed: %d %s", phone, role, vRec.Code, vRec.Body.String())
		}
		var vRes struct {
			AccessToken string                 `json:"access_token"`
			Citizen     *models.CitizenSummary `json:"citizen"`
		}
		_ = json.Unmarshal(vRec.Body.Bytes(), &vRes)
		cid := ""
		if vRes.Citizen != nil {
			cid = vRes.Citizen.ID
		}
		return vRes.AccessToken, cid
	}

	tokA, cidA := otpLogin(rDemo, "9801010101", "citizen", "Citizen A")
	tokB, cidB := otpLogin(rDemo, "9802020202", "citizen", "Citizen B")

	// Upload Citizen B doc, run Voice Turn (creating convB), and create Application B.
	var docBBody bytes.Buffer
	mw := multipart.NewWriter(&docBBody)
	_ = mw.WriteField("doc_type_hint", "aadhaar")
	_ = mw.WriteField("auto_verify", "true")
	part, _ := mw.CreateFormFile("file", "citizen_b_aadhaar.txt")
	_, _ = part.Write([]byte("UIDAI Aadhaar\nName: Citizen B\nAadhaar: 1212 3434 5656"))
	_ = mw.Close()
	upBReq := httptest.NewRequest(http.MethodPost, "/api/v1/citizens/"+cidB+"/documents", &docBBody)
	upBReq.Header.Set("Content-Type", mw.FormDataContentType())
	upBReq.Header.Set("Authorization", "Bearer "+tokB)
	upBRec := httptest.NewRecorder()
	rDemo.ServeHTTP(upBRec, upBReq)
	if upBRec.Code != http.StatusCreated {
		t.Fatalf("upload doc B failed: %d %s", upBRec.Code, upBRec.Body.String())
	}
	var upBResp struct {
		Document models.CitizenDocument `json:"document"`
	}
	_ = json.Unmarshal(upBRec.Body.Bytes(), &upBResp)

	vtBBody, _ := json.Marshal(models.VoiceTurnRequest{CitizenID: cidB, Transcript: "Apply for PM-KISAN", Language: "en-IN"})
	vtBReq := httptest.NewRequest(http.MethodPost, "/api/v1/voice/turn", bytes.NewReader(vtBBody))
	vtBReq.Header.Set("Authorization", "Bearer "+tokB)
	vtBRec := httptest.NewRecorder()
	rDemo.ServeHTTP(vtBRec, vtBReq)
	if vtBRec.Code != http.StatusOK {
		t.Fatalf("voice turn B failed: %d", vtBRec.Code)
	}
	var vtBResp models.VoiceTurnResponse
	_ = json.Unmarshal(vtBRec.Body.Bytes(), &vtBResp)

	afBBody, _ := json.Marshal(map[string]any{
		"citizen_id":      cidB,
		"scheme_slug":     "pm-kisan",
		"conversation_id": vtBResp.ConversationID,
	})
	afBReq := httptest.NewRequest(http.MethodPost, "/api/v1/applications/autofill", bytes.NewReader(afBBody))
	afBReq.Header.Set("Authorization", "Bearer "+tokB)
	afBRec := httptest.NewRecorder()
	rDemo.ServeHTTP(afBRec, afBReq)
	if afBRec.Code != http.StatusOK {
		t.Fatalf("autofill B failed: %d", afBRec.Code)
	}
	var afBResp struct {
		Application models.Application `json:"application"`
	}
	_ = json.Unmarshal(afBRec.Body.Bytes(), &afBResp)
	appBID := afBResp.Application.ID

	// --- TEST SUITE 1: Citizen A attempting to access/mutate Citizen B's docs, apps, conv, RAG, CSC ---
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/citizens/" + cidB + "/documents", ""},
		{http.MethodGet, "/api/v1/citizens/" + cidB + "/lineup", ""},
		{http.MethodPatch, "/api/v1/documents/" + upBResp.Document.ID + "/verify", `{"is_verified_by_user":true}`},
		{http.MethodDelete, "/api/v1/documents/" + upBResp.Document.ID, ""},
		{http.MethodGet, "/api/v1/applications/" + appBID, ""},
		{http.MethodPatch, "/api/v1/applications/" + appBID, `{"form_data":{"applicant_name":"Hijacked"}}`},
		{http.MethodPost, "/api/v1/applications/" + appBID + "/submit", `{}`},
		{http.MethodGet, "/api/v1/applications/" + appBID + "/pdf", ""},
		{http.MethodPost, "/api/v1/applications/autofill", `{"citizen_id":"` + cidA + `","scheme_slug":"pm-kisan","conversation_id":"` + vtBResp.ConversationID + `"}`},
		{http.MethodPost, "/api/v1/voice/turn", `{"citizen_id":"` + cidB + `","transcript":"hello","language":"en-IN"}`},
		{http.MethodPost, "/api/v1/voice/turn", `{"citizen_id":"` + cidA + `","conversation_id":"` + vtBResp.ConversationID + `","transcript":"hello","language":"en-IN"}`},
		{http.MethodGet, "/api/v1/rag/search?q=kisan&citizen_id=" + cidB, ""},
		{http.MethodGet, "/api/v1/csc/dashboard", ""},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer "+tokA)
		if tc.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		rDemo.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("Citizen A -> %s %s expected 403 Forbidden, got %d: %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// --- TEST SUITE 2: CSC Operator Isolation + Walk-in Citizen Phone Takeover Block ---
	tokCSC1, _ := otpLogin(rDemo, "9855000001", "csc_operator", "CSC Op One")
	tokCSC2, _ := otpLogin(rDemo, "9855000002", "csc_operator", "CSC Op Two")

	// Operator 1 creates Citizen X (with phone 9855555555) and confidential Citizen Y.
	mkWalkin := func(tok, name, phone string) string {
		b, _ := json.Marshal(map[string]any{"full_name": name, "phone": phone, "state_code": "MP", "consent_given": true})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/citizens", bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		rDemo.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create walkin failed: %d %s", rec.Code, rec.Body.String())
		}
		var res struct {
			Citizen models.CitizenSummary `json:"citizen"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &res)
		return res.Citizen.ID
	}
	cidX := mkWalkin(tokCSC1, "Walkin X", "+919855555555")
	cidY := mkWalkin(tokCSC1, "Confidential Y", "+919855555556")

	// Operator 1 creates conversation on Citizen X, then tries to splice it into Citizen Y -> 403!
	vtXReq := httptest.NewRequest(http.MethodPost, "/api/v1/voice/turn", bytes.NewBufferString(`{"citizen_id":"`+cidX+`","transcript":"PM KISAN details","language":"en-IN"}`))
	vtXReq.Header.Set("Authorization", "Bearer "+tokCSC1)
	vtXRec := httptest.NewRecorder()
	rDemo.ServeHTTP(vtXRec, vtXReq)
	var vtXResp models.VoiceTurnResponse
	_ = json.Unmarshal(vtXRec.Body.Bytes(), &vtXResp)

	spliceReq := httptest.NewRequest(http.MethodPost, "/api/v1/voice/turn", bytes.NewBufferString(`{"citizen_id":"`+cidY+`","conversation_id":"`+vtXResp.ConversationID+`","transcript":"yes apply","language":"en-IN"}`))
	spliceReq.Header.Set("Authorization", "Bearer "+tokCSC1)
	spliceRec := httptest.NewRecorder()
	rDemo.ServeHTTP(spliceRec, spliceReq)
	if spliceRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when CSC splices Citizen X conversation into Citizen Y, got %d: %s", spliceRec.Code, spliceRec.Body.String())
	}

	// Operator 2 MUST NOT read Citizen X or batch upload to Citizen X or see Walkin X in CSC dashboard.
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/citizens/" + cidX, ""},
		{http.MethodPatch, "/api/v1/citizens/" + cidX, `{"full_name":"Tampered"}`},
		{http.MethodGet, "/api/v1/rag/search?q=kisan&citizen_id=" + cidX, ""},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer "+tokCSC2)
		rec := httptest.NewRecorder()
		rDemo.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("CSC Operator 2 -> %s %s expected 403 Forbidden, got %d", tc.method, tc.path, rec.Code)
		}
	}
	dash2Req := httptest.NewRequest(http.MethodGet, "/api/v1/csc/dashboard", nil)
	dash2Req.Header.Set("Authorization", "Bearer "+tokCSC2)
	dash2Rec := httptest.NewRecorder()
	rDemo.ServeHTTP(dash2Rec, dash2Req)
	if dash2Rec.Code != http.StatusOK || strings.Contains(dash2Rec.Body.String(), cidX) {
		t.Fatalf("CSC Operator 2 dashboard leaked Operator 1 citizen! code=%d body=%s", dash2Rec.Code, dash2Rec.Body.String())
	}

	// Walk-in Citizen X logs in via OTP with phone 9855555555 -> MUST NOT adopt CSC Operator 1 UUID or read Citizen Y!
	tokWalkinSelf, cidWalkinSelf := otpLogin(rDemo, "9855555555", "citizen", "Walkin Self")
	if cidWalkinSelf == cidX || cidWalkinSelf == cidY {
		t.Fatalf("Walk-in phone login adopted CSC operator record ID (%s) instead of isolated citizen profile", cidWalkinSelf)
	}
	yCheckReq := httptest.NewRequest(http.MethodGet, "/api/v1/citizens/"+cidY, nil)
	yCheckReq.Header.Set("Authorization", "Bearer "+tokWalkinSelf)
	yCheckRec := httptest.NewRecorder()
	rDemo.ServeHTTP(yCheckRec, yCheckReq)
	if yCheckRec.Code != http.StatusForbidden {
		t.Fatalf("CRITICAL IDOR: Walkin Citizen X accessed CSC Operator's Confidential Citizen Y! got %d", yCheckRec.Code)
	}

	// --- TEST SUITE 3: Role Escalation Blocks (X-Demo-Role, admin OTP, user_metadata, non-demo CSC allowlist) ---
	for _, badDemoRole := range []string{"admin", "csc_operator_super", "superuser", "operator_root"} {
		hReq := httptest.NewRequest(http.MethodGet, "/api/v1/citizens", nil)
		hReq.Header.Set("X-Demo-Role", badDemoRole)
		hRec := httptest.NewRecorder()
		rDemo.ServeHTTP(hRec, hReq)
		if hRec.Code != http.StatusForbidden {
			t.Fatalf("X-Demo-Role=%q expected 403 INVALID_DEMO_ROLE, got %d: %s", badDemoRole, hRec.Code, hRec.Body.String())
		}
	}

	adminSendReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/otp/send", bytes.NewBufferString(`{"phone":"9899000001","role":"admin"}`))
	adminSendReq.RemoteAddr = "203.0.113.99:4444"
	adminSendRec := httptest.NewRecorder()
	rDemo.ServeHTTP(adminSendRec, adminSendReq)
	if adminSendRec.Code != http.StatusForbidden {
		t.Fatalf("OTP send requesting admin role expected 403 ROLE_NOT_ALLOWED, got %d: %s", adminSendRec.Code, adminSendRec.Body.String())
	}

	// Non-demo router enforcing strict JWT & CSC_OPERATOR_PHONES allowlist
	rProdAuth := handler.NewRouter(handler.Dependencies{
		Store:             mem,
		AI:                ai,
		Storage:           storage.NewMemoryObjectStorage(),
		Retriever:         retriever,
		Orchestrator:      orch,
		AllowedOrigins:    []string{"http://localhost:3000"},
		JWTSecret:         jwtSecret,
		DemoMode:          false,
		Env:               "production",
		CSCOperatorPhones: []string{"9999000011"},
	})

	// Unlisted phone requesting csc_operator outside demo mode MUST fail with 403.
	unlistedCSCReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/otp/send", bytes.NewBufferString(`{"phone":"9877777777","role":"csc_operator"}`))
	unlistedCSCReq.RemoteAddr = "203.0.113.100:5555"
	unlistedCSCRec := httptest.NewRecorder()
	rProdAuth.ServeHTTP(unlistedCSCRec, unlistedCSCReq)
	if unlistedCSCRec.Code != http.StatusForbidden {
		t.Fatalf("unlisted CSC phone in non-demo expected 403 ROLE_NOT_ALLOWED, got %d: %s", unlistedCSCRec.Code, unlistedCSCRec.Body.String())
	}

	// Allowlisted phone 9999000011 succeeds in non-demo!
	allowCSCReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/otp/send", bytes.NewBufferString(`{"phone":"9999000011","role":"csc_operator"}`))
	allowCSCReq.RemoteAddr = "203.0.113.101:5555"
	allowCSCRec := httptest.NewRecorder()
	rProdAuth.ServeHTTP(allowCSCRec, allowCSCReq)
	if allowCSCRec.Code != http.StatusOK {
		t.Fatalf("allowlisted CSC phone expected 200, got %d: %s", allowCSCRec.Code, allowCSCRec.Body.String())
	}

	signCustomJWT := func(secret string, claims jwt.MapClaims) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		s, err := tok.SignedString([]byte(secret))
		if err != nil {
			t.Fatalf("sign jwt: %v", err)
		}
		return s
	}

	// Supabase user_metadata.role = "admin" MUST NEVER grant admin/CSC privileges!
	userMetaEscTok := signCustomJWT(jwtSecret, jwt.MapClaims{
		"sub":           "77777777-0000-0000-0000-000000000001",
		"user_metadata": map[string]any{"role": "admin"},
		"exp":           time.Now().Add(time.Hour).Unix(),
	})
	escDashReq := httptest.NewRequest(http.MethodGet, "/api/v1/csc/dashboard", nil)
	escDashReq.Header.Set("Authorization", "Bearer "+userMetaEscTok)
	escDashRec := httptest.NewRecorder()
	rProdAuth.ServeHTTP(escDashRec, escDashReq)
	if escDashRec.Code != http.StatusForbidden {
		t.Fatalf("user_metadata.role=admin escalation expected 403, got %d: %s", escDashRec.Code, escDashRec.Body.String())
	}
	escReadReq := httptest.NewRequest(http.MethodGet, "/api/v1/citizens/"+cidA, nil)
	escReadReq.Header.Set("Authorization", "Bearer "+userMetaEscTok)
	escReadRec := httptest.NewRecorder()
	rProdAuth.ServeHTTP(escReadRec, escReadReq)
	if escReadRec.Code != http.StatusForbidden {
		t.Fatalf("user_metadata.role=admin reading Citizen A expected 403, got %d", escReadRec.Code)
	}

	// --- TEST SUITE 4: Admin Valid vs Invalid Permissions ---
	wrongSecretAdmin := signCustomJWT("completely-wrong-signing-secret-xyz", jwt.MapClaims{
		"sub":          "99999999-0000-0000-0000-000000000001",
		"app_metadata": map[string]any{"role": "admin"},
		"exp":          time.Now().Add(time.Hour).Unix(),
	})
	expiredAdmin := signCustomJWT(jwtSecret, jwt.MapClaims{
		"sub":          "99999999-0000-0000-0000-000000000001",
		"app_metadata": map[string]any{"role": "admin"},
		"exp":          time.Now().Add(-time.Hour).Unix(),
	})
	for name, badTok := range map[string]string{
		"wrong_secret": wrongSecretAdmin,
		"expired":      expiredAdmin,
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/citizens", nil)
		req.Header.Set("Authorization", "Bearer "+badTok)
		rec := httptest.NewRecorder()
		rProdAuth.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("invalid admin token (%s) expected 401, got %d", name, rec.Code)
		}
	}

	validAdmin := signCustomJWT(jwtSecret, jwt.MapClaims{
		"sub":          "99999999-0000-0000-0000-000000000001",
		"app_metadata": map[string]any{"role": "admin"},
		"exp":          time.Now().Add(time.Hour).Unix(),
	})
	admListReq := httptest.NewRequest(http.MethodGet, "/api/v1/citizens", nil)
	admListReq.Header.Set("Authorization", "Bearer "+validAdmin)
	admListRec := httptest.NewRecorder()
	rProdAuth.ServeHTTP(admListRec, admListReq)
	if admListRec.Code != http.StatusOK || !strings.Contains(admListRec.Body.String(), cidA) || !strings.Contains(admListRec.Body.String(), cidB) {
		t.Fatalf("valid admin expected 200 seeing multiple tenants, got %d", admListRec.Code)
	}
	admAppPatchReq := httptest.NewRequest(http.MethodPatch, "/api/v1/applications/"+appBID, bytes.NewBufferString(`{"form_data":{"district":"Bhopal"}}`))
	admAppPatchReq.Header.Set("Authorization", "Bearer "+validAdmin)
	admAppPatchRec := httptest.NewRecorder()
	rProdAuth.ServeHTTP(admAppPatchRec, admAppPatchReq)
	if admAppPatchRec.Code != http.StatusOK {
		t.Fatalf("valid admin patching application expected 200, got %d: %s", admAppPatchRec.Code, admAppPatchRec.Body.String())
	}
}

func TestPortalWorkflowStateMachineSecurityAndHonesty(t *testing.T) {
	jwtSecret := "test-portal-jwt-secret-32chars-xyz"
	r := setupTestRouter(t, jwtSecret, false)

	// 1. Portal Registry honesty checks
	regReq := httptest.NewRequest(http.MethodGet, "/api/v1/portal-registry/pm-kisan", nil)
	regRec := httptest.NewRecorder()
	r.ServeHTTP(regRec, regReq)
	if regRec.Code != http.StatusOK {
		t.Fatalf("portal-registry pm-kisan expected 200, got %d: %s", regRec.Code, regRec.Body.String())
	}
	var regResp struct {
		Entry struct {
			SchemeID          string `json:"scheme_id"`
			IntegrationMethod string `json:"integration_method"`
			LiveDOMVerified   bool   `json:"live_dom_verified"`
			FieldMappings     []struct {
				PortalStep           string   `json:"portal_step"`
				VerifiedDOMSelectors []string `json:"verified_dom_selectors"`
			} `json:"field_mappings"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(regRec.Body.Bytes(), &regResp); err != nil {
		t.Fatalf("decode registry response: %v", err)
	}
	if regResp.Entry.IntegrationMethod != "browser_assisted" || !regResp.Entry.LiveDOMVerified {
		t.Fatalf("unexpected PM-KISAN registry metadata: %+v", regResp.Entry)
	}
	for _, fm := range regResp.Entry.FieldMappings {
		if fm.PortalStep != "step1_initial_gate" && len(fm.VerifiedDOMSelectors) != 0 {
			t.Fatalf("Stage 2+ unverified DOM selectors must stay empty while auth-gated, got: %v", fm.VerifiedDOMSelectors)
		}
	}

	unkReq := httptest.NewRequest(http.MethodGet, "/api/v1/portal-registry/myscheme-unknown", nil)
	unkRec := httptest.NewRecorder()
	r.ServeHTTP(unkRec, unkReq)
	if unkRec.Code != http.StatusOK || !strings.Contains(unkRec.Body.String(), `"guided_handoff"`) {
		t.Fatalf("unknown scheme expected guided_handoff fallback, got %d: %s", unkRec.Code, unkRec.Body.String())
	}

	signCitizenJWT := func(sub string) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"sub":          sub,
			"app_metadata": map[string]any{"role": "citizen"},
			"exp":          time.Now().Add(time.Hour).Unix(),
		})
		s, err := tok.SignedString([]byte(jwtSecret))
		if err != nil {
			t.Fatalf("sign jwt: %v", err)
		}
		return s
	}
	tokA := signCitizenJWT("aaaa1111-1111-1111-1111-111111111111")
	tokB := signCitizenJWT("bbbb2222-2222-2222-2222-222222222222")

	// 2. Create Citizen A with complete non-sensitive PM-KISAN profile data + raw secret in extra field to verify minimization
	cBody := `{
		"full_name": "Kisan Kumar",
		"phone": "+919800001122",
		"state_code": "MP",
		"district": "Sehore",
		"consent_given": true,
		"profile_data": {
			"aadhaar_number": "123456789012",
			"masked_id_number": "XXXX-XXXX-9012",
			"gender": "Male",
			"dob": "1985-05-12",
			"account_number": "112233445566",
			"ifsc_code": "SBIN0001234",
			"khasra_number": "142/2",
			"land_area_hectares": 1.2,
			"rural_urban": "Rural"
		}
	}`
	cReq := httptest.NewRequest(http.MethodPost, "/api/v1/citizens", strings.NewReader(cBody))
	cReq.Header.Set("Authorization", "Bearer "+tokA)
	cRec := httptest.NewRecorder()
	r.ServeHTTP(cRec, cReq)
	if cRec.Code != http.StatusCreated {
		t.Fatalf("create citizen expected 201, got %d: %s", cRec.Code, cRec.Body.String())
	}
	var cResp struct {
		Citizen struct {
			ID string `json:"id"`
		} `json:"citizen"`
	}
	_ = json.Unmarshal(cRec.Body.Bytes(), &cResp)
	cidA := cResp.Citizen.ID

	// Upload required PM-KISAN documents (aadhaar, bank_passbook, land_record) so high missing-doc risk clears
	for _, docType := range []string{"aadhaar", "bank_passbook", "land_record"} {
		var upBody bytes.Buffer
		mw := multipart.NewWriter(&upBody)
		_ = mw.WriteField("doc_type_hint", docType)
		_ = mw.WriteField("auto_verify", "true")
		part, _ := mw.CreateFormFile("file", docType+".txt")
		_, _ = part.Write([]byte("Name: Kisan Kumar\nType: " + docType))
		_ = mw.Close()

		upReq := httptest.NewRequest(http.MethodPost, "/api/v1/citizens/"+cidA+"/documents", &upBody)
		upReq.Header.Set("Content-Type", mw.FormDataContentType())
		upReq.Header.Set("Authorization", "Bearer "+tokA)
		upRec := httptest.NewRecorder()
		r.ServeHTTP(upRec, upReq)
		if upRec.Code != http.StatusCreated {
			t.Fatalf("upload %s expected 201, got %d: %s", docType, upRec.Code, upRec.Body.String())
		}
	}

	// Autofill PM-KISAN
	afReq := httptest.NewRequest(http.MethodPost, "/api/v1/applications/autofill", strings.NewReader(`{"citizen_id":"`+cidA+`","scheme_slug":"pm-kisan"}`))
	afReq.Header.Set("Authorization", "Bearer "+tokA)
	afRec := httptest.NewRecorder()
	r.ServeHTTP(afRec, afReq)
	if afRec.Code != http.StatusOK {
		t.Fatalf("autofill expected 200, got %d: %s", afRec.Code, afRec.Body.String())
	}
	var afResp struct {
		Application models.Application `json:"application"`
	}
	_ = json.Unmarshal(afRec.Body.Bytes(), &afResp)
	appID := afResp.Application.ID

	// Fill any remaining schema required fields on app so prepare proceeds cleanly
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/v1/applications/"+appID, strings.NewReader(`{
		"form_data": {
			"applicant_name": "Kisan Kumar",
			"aadhaar_masked": "XXXX-XXXX-9012",
			"mobile_number": "+919800001122",
			"state_code": "MP",
			"district": "Sehore",
			"land_khasra_number": "142/2",
			"land_area_hectares": 1.2,
			"bank_name": "State Bank of India",
			"bank_account_number": "112233445566",
			"ifsc_code": "SBIN0001234",
			"family_govt_employee_or_taxpayer": "No"
		}
	}`))
	patchReq.Header.Set("Authorization", "Bearer "+tokA)
	patchRec := httptest.NewRecorder()
	r.ServeHTTP(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("patch app expected 200, got %d: %s", patchRec.Code, patchRec.Body.String())
	}

	// Local /submit preserves PortalState = READY_TO_APPLY and leaves ExternalRef empty (never SUBMITTED!)
	locSubReq := httptest.NewRequest(http.MethodPost, "/api/v1/applications/"+appID+"/submit", strings.NewReader(`{"acknowledge_medium_risk":true}`))
	locSubReq.Header.Set("Authorization", "Bearer "+tokA)
	locSubRec := httptest.NewRecorder()
	r.ServeHTTP(locSubRec, locSubReq)
	if locSubRec.Code != http.StatusOK {
		t.Fatalf("local /submit expected 200, got %d: %s", locSubRec.Code, locSubRec.Body.String())
	}
	var locSubResp struct {
		Application models.Application `json:"application"`
	}
	_ = json.Unmarshal(locSubRec.Body.Bytes(), &locSubResp)
	if locSubResp.Application.PortalState == "SUBMITTED" || locSubResp.Application.ExternalRef != "" {
		t.Fatalf("local packet /submit MUST NOT mark portal SUBMITTED or populate external_ref, got state=%q ref=%q", locSubResp.Application.PortalState, locSubResp.Application.ExternalRef)
	}

	// 3. Cross-tenant Tenant B blocked from prepare/state/confirm/delete Citizen A
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/v1/applications/" + appID + "/portal-session/prepare", `{"portal_consent":true,"acknowledge_medium_risks":true}`},
		{http.MethodPost, "/api/v1/applications/" + appID + "/portal-session/state", `{"target_state":"AWAITING_USER_ACTION"}`},
		{http.MethodPost, "/api/v1/applications/" + appID + "/portal-session/confirm", `{"final_review_approved":true,"external_ref":"MP99999"}`},
		{http.MethodDelete, "/api/v1/citizens/" + cidA, ``},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer "+tokB)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("cross-tenant %s %s expected 403, got %d: %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// 4. Prepare without portal_consent -> 422
	noConReq := httptest.NewRequest(http.MethodPost, "/api/v1/applications/"+appID+"/portal-session/prepare", strings.NewReader(`{"portal_consent":false,"acknowledge_medium_risks":true}`))
	noConReq.Header.Set("Authorization", "Bearer "+tokA)
	noConRec := httptest.NewRecorder()
	r.ServeHTTP(noConRec, noConReq)
	if noConRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("prepare without consent expected 422, got %d: %s", noConRec.Code, noConRec.Body.String())
	}

	// 5. Prepare WITH portal_consent -> 200 PORTAL_OPENED & zero raw Aadhaar leak
	prepReq := httptest.NewRequest(http.MethodPost, "/api/v1/applications/"+appID+"/portal-session/prepare", strings.NewReader(`{"portal_consent":true,"rural_urban":"Rural","acknowledge_medium_risks":true}`))
	prepReq.Header.Set("Authorization", "Bearer "+tokA)
	prepRec := httptest.NewRecorder()
	r.ServeHTTP(prepRec, prepReq)
	if prepRec.Code != http.StatusOK {
		t.Fatalf("prepare with consent expected 200, got %d: %s", prepRec.Code, prepRec.Body.String())
	}
	if strings.Contains(prepRec.Body.String(), "123456789012") {
		t.Fatalf("raw Aadhaar number leaked into portal session plan response!")
	}
	if !strings.Contains(prepRec.Body.String(), `"portal_state":"PORTAL_OPENED"`) {
		t.Fatalf("expected portal_state=PORTAL_OPENED, got: %s", prepRec.Body.String())
	}

	// 6. Direct state transition to SUBMITTED without confirm evidence MUST fail (422)
	bypassReq := httptest.NewRequest(http.MethodPost, "/api/v1/applications/"+appID+"/portal-session/state", strings.NewReader(`{"target_state":"SUBMITTED"}`))
	bypassReq.Header.Set("Authorization", "Bearer "+tokA)
	bypassRec := httptest.NewRecorder()
	r.ServeHTTP(bypassRec, bypassReq)
	if bypassRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("direct SUBMITTED bypass expected 422, got %d", bypassRec.Code)
	}

	// 7. State machine transition + failure + recovery -> READY_FOR_FINAL_REVIEW
	for _, stBody := range []string{
		`{"target_state":"AWAITING_USER_ACTION"}`,
		`{"target_state":"FAILED","error_message":"Portal session timed out during OTP"}`,
		`{"target_state":"PORTAL_OPENED"}`,
		`{"target_state":"READY_FOR_FINAL_REVIEW"}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/applications/"+appID+"/portal-session/state", strings.NewReader(stBody))
		req.Header.Set("Authorization", "Bearer "+tokA)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("state transition %s expected 200, got %d: %s", stBody, rec.Code, rec.Body.String())
		}
	}

	// 8. Reject local JS- ack ref or unapproved review on /confirm
	for _, badConfirm := range []string{
		`{"final_review_approved":true,"external_ref":"JS-PM-KISAN-1234","portal_url":"https://pmkisan.gov.in","acknowledgement_text":"ok","status_verification_source":"official_portal_acknowledgement"}`,
		`{"final_review_approved":false,"external_ref":"MP99887766","portal_url":"https://pmkisan.gov.in","acknowledgement_text":"ok","status_verification_source":"official_portal_acknowledgement"}`,
		`{"final_review_approved":true,"external_ref":"MP99887766","portal_url":"https://pmkisan.gov.in","acknowledgement_text":"ok","status_verification_source":"local_simulation"}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/applications/"+appID+"/portal-session/confirm", strings.NewReader(badConfirm))
		req.Header.Set("Authorization", "Bearer "+tokA)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid confirmation %s expected 422, got %d: %s", badConfirm, rec.Code, rec.Body.String())
		}
	}

	// 9. Valid official confirmation -> SUBMITTED & strips cookie/secret keys from extra_evidence
	goodConfirm := `{
		"final_review_approved": true,
		"external_ref": "PMKISAN2026MP8899",
		"portal_name": "PM-KISAN Official Portal",
		"portal_url": "https://pmkisan.gov.in/RegistrationFormNew.aspx",
		"acknowledgement_text": "Farmer registration number PMKISAN2026MP8899 submitted for verification.",
		"status_verification_source": "official_portal_acknowledgement",
		"extra_evidence": {"session_cookie": "secret-should-strip", "verified_by": "citizen_self"}
	}`
	okReq := httptest.NewRequest(http.MethodPost, "/api/v1/applications/"+appID+"/portal-session/confirm", strings.NewReader(goodConfirm))
	okReq.Header.Set("Authorization", "Bearer "+tokA)
	okRec := httptest.NewRecorder()
	r.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("valid confirm expected 200, got %d: %s", okRec.Code, okRec.Body.String())
	}
	if strings.Contains(okRec.Body.String(), "secret-should-strip") {
		t.Fatalf("sensitive cookie key leaked into stored submission_evidence")
	}
	if !strings.Contains(okRec.Body.String(), `"external_ref":"PMKISAN2026MP8899"`) || !strings.Contains(okRec.Body.String(), `"portal_state":"SUBMITTED"`) {
		t.Fatalf("expected external_ref and SUBMITTED state, got: %s", okRec.Body.String())
	}

	// 10. Citizen data deletion & erasure endpoint
	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/citizens/"+cidA, nil)
	delReq.Header.Set("Authorization", "Bearer "+tokA)
	delRec := httptest.NewRecorder()
	r.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK || !strings.Contains(delRec.Body.String(), `"deleted":true`) || !strings.Contains(delRec.Body.String(), `"docs_purged":3`) {
		t.Fatalf("citizen delete expected 200 deleted=true & docs_purged=3, got %d: %s", delRec.Code, delRec.Body.String())
	}
	afterReq := httptest.NewRequest(http.MethodGet, "/api/v1/citizens/"+cidA, nil)
	afterReq.Header.Set("Authorization", "Bearer "+tokA)
	afterRec := httptest.NewRecorder()
	r.ServeHTTP(afterRec, afterReq)
	if afterRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 reading deleted citizen, got %d", afterRec.Code)
	}
}

func TestAIMonitorStepEndpoint(t *testing.T) {
	r := setupTestRouter(t, "", true)

	payload := `{
		"scheme_slug": "pm-yasasvipmsobcebcdnts",
		"scheme_name": "PM-YASASVI Post-Matric Scholarship",
		"current_url": "https://www.myscheme.gov.in/",
		"page_title": "myScheme",
		"citizen_profile": {"age": 25, "gender": "Female", "is_student": true},
		"controls": [],
		"search_boxes": [{"index": 0, "tag": "button", "label": "Enter scheme name to search...", "is_trigger": true}],
		"clickables": [{"index": 0, "tag": "button", "text": "Find Schemes For You"}]
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/portal/ai-monitor", strings.NewReader(payload))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("ai-monitor expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var dec gemini.PortalMonitorDecision
	if err := json.Unmarshal(rec.Body.Bytes(), &dec); err != nil {
		t.Fatalf("unmarshal ai-monitor response: %v", err)
	}
	if dec.Mode != "SEARCH" || dec.SearchQuery == "" {
		t.Fatalf("expected SEARCH decision from /portal/ai-monitor, got %+v", dec)
	}
}
