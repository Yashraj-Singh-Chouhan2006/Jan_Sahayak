package store

import (
	"context"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/middleware"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/ocr"
	"github.com/google/uuid"
)

const (
	// DemoRameshCitizenID is the primary seeded citizen profile for voice-to-form testing.
	DemoRameshCitizenID = "11111111-1111-1111-1111-111111111101"
	// DemoSunitaCitizenID has a deliberate Aadhaar vs Bank Passbook name mismatch warning.
	DemoSunitaCitizenID = "11111111-1111-1111-1111-111111111102"
	// DemoMohanCitizenID has a deliberate expired income certificate warning.
	DemoMohanCitizenID = "11111111-1111-1111-1111-111111111103"
)

// MemoryStore implements Store in memory with realistic dummy data and cosine similarity search.
type MemoryStore struct {
	mu            sync.RWMutex
	schemes       map[string]models.Scheme
	chunksBySlug  map[string][]models.SchemeChunk
	citizens      map[string]models.Citizen
	documents     map[string]models.CitizenDocument
	conversations map[string]models.Conversation
	turns         map[string][]models.ConversationTurn
	applications  map[string]models.Application
}

// NewMemoryStore creates an initialized in-memory store seeded with dummy citizens & vault docs.
func NewMemoryStore() *MemoryStore {
	s := &MemoryStore{
		schemes:       make(map[string]models.Scheme),
		chunksBySlug:  make(map[string][]models.SchemeChunk),
		citizens:      make(map[string]models.Citizen),
		documents:     make(map[string]models.CitizenDocument),
		conversations: make(map[string]models.Conversation),
		turns:         make(map[string][]models.ConversationTurn),
		applications:  make(map[string]models.Application),
	}
	s.seedDummyData()
	return s
}

func (m *MemoryStore) Mode() string { return "memory-demo" }
func (m *MemoryStore) Ping(_ context.Context) error { return nil }
func (m *MemoryStore) Close() {}

func (m *MemoryStore) UpsertSchemeAndChunks(_ context.Context, scheme *models.Scheme, chunks []models.SchemeChunk) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if scheme.ID == "" {
		if existing, ok := m.schemes[scheme.Slug]; ok {
			scheme.ID = existing.ID
		} else {
			scheme.ID = uuid.NewString()
		}
	}
	m.schemes[scheme.Slug] = *scheme

	stored := make([]models.SchemeChunk, len(chunks))
	for i, c := range chunks {
		if c.ID == "" {
			c.ID = uuid.NewString()
		}
		c.SchemeID = scheme.ID
		stored[i] = c
	}
	m.chunksBySlug[scheme.Slug] = stored
	return nil
}

func (m *MemoryStore) ListSchemes(_ context.Context, stateCode, category, query string) ([]models.Scheme, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	q := strings.ToLower(strings.TrimSpace(query))
	st := strings.ToUpper(strings.TrimSpace(stateCode))
	cat := strings.ToLower(strings.TrimSpace(category))

	var out []models.Scheme
	for _, sc := range m.schemes {
		if !sc.IsActive {
			continue
		}
		if st != "" && st != "ALL" && sc.StateCode != "ALL" && sc.StateCode != st {
			continue
		}
		if cat != "" && sc.Category != cat {
			continue
		}
		if q != "" {
			blob := strings.ToLower(sc.Slug + " " + sc.NameEn + " " + sc.NameHi + " " + sc.BenefitSummaryEn + " " + sc.Category)
			if !strings.Contains(blob, q) {
				continue
			}
		}
		out = append(out, sc)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, nil
}

func (m *MemoryStore) GetSchemeBySlug(_ context.Context, slug string) (*models.Scheme, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	sc, ok := m.schemes[slug]
	if !ok {
		return nil, ErrNotFound
	}
	cp := sc
	return &cp, nil
}

func (m *MemoryStore) SearchSchemeChunks(_ context.Context, queryVec []float32, stateCode, schemeSlug string, limit int) ([]models.SchemeChunk, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	st := strings.ToUpper(strings.TrimSpace(stateCode))
	var scored []models.SchemeChunk

	for slug, chunks := range m.chunksBySlug {
		if schemeSlug != "" && slug != schemeSlug {
			continue
		}
		sc := m.schemes[slug]
		if !sc.IsActive {
			continue
		}
		if st != "" && st != "ALL" && sc.StateCode != "ALL" && sc.StateCode != st {
			continue
		}
		for _, ch := range chunks {
			sim := cosineSimilarity(queryVec, ch.Embedding)
			cp := ch
			cp.Similarity = sim
			scored = append(scored, cp)
		}
	}

	sort.Slice(scored, func(i, j int) bool {
		return scored[i].Similarity > scored[j].Similarity
	})

	if limit > 0 && len(scored) > limit {
		scored = scored[:limit]
	}
	return scored, nil
}

func (m *MemoryStore) CreateCitizen(_ context.Context, citizen *models.Citizen) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if citizen.ID == "" {
		citizen.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	if citizen.CreatedAt.IsZero() {
		citizen.CreatedAt = now
	}
	citizen.UpdatedAt = now
	if citizen.ProfileData == nil {
		citizen.ProfileData = map[string]any{}
	}
	if citizen.ProfileProvenance == nil {
		citizen.ProfileProvenance = map[string]models.ProvenanceEntry{}
	}
	m.citizens[citizen.ID] = *citizen
	return nil
}

func (m *MemoryStore) ListCitizens(_ context.Context, claims models.UserClaims) ([]models.CitizenSummary, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var out []models.CitizenSummary
	for _, c := range m.citizens {
		if !canAccessCitizen(claims, c) {
			continue
		}
		out = append(out, m.buildCitizenSummaryLocked(c))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (m *MemoryStore) GetCitizen(_ context.Context, claims models.UserClaims, citizenID string) (*models.CitizenSummary, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	c, ok := m.citizens[citizenID]
	if !ok {
		return nil, ErrNotFound
	}
	if !canAccessCitizen(claims, c) {
		return nil, ErrForbidden
	}
	summary := m.buildCitizenSummaryLocked(c)
	return &summary, nil
}

func (m *MemoryStore) UpdateCitizen(_ context.Context, claims models.UserClaims, citizen *models.Citizen) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.citizens[citizen.ID]
	if !ok {
		return ErrNotFound
	}
	if !canAccessCitizen(claims, existing) {
		return ErrForbidden
	}
	citizen.UpdatedAt = time.Now().UTC()
	m.citizens[citizen.ID] = *citizen
	return nil
}

func (m *MemoryStore) CreateDocument(_ context.Context, doc *models.CitizenDocument) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if doc.ID == "" {
		doc.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	doc.CreatedAt = now
	doc.UpdatedAt = now
	m.documents[doc.ID] = *doc
	return nil
}

func (m *MemoryStore) ListDocumentsByCitizen(_ context.Context, claims models.UserClaims, citizenID string) ([]models.CitizenDocument, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	c, ok := m.citizens[citizenID]
	if !ok {
		return nil, ErrNotFound
	}
	if !canAccessCitizen(claims, c) {
		return nil, ErrForbidden
	}
	var out []models.CitizenDocument
	for _, d := range m.documents {
		if d.CitizenID == citizenID {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (m *MemoryStore) GetDocument(_ context.Context, claims models.UserClaims, docID string) (*models.CitizenDocument, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	d, ok := m.documents[docID]
	if !ok {
		return nil, ErrNotFound
	}
	c, ok := m.citizens[d.CitizenID]
	if !ok || !canAccessCitizen(claims, c) {
		return nil, ErrForbidden
	}
	cp := d
	return &cp, nil
}

func (m *MemoryStore) UpdateDocument(_ context.Context, doc *models.CitizenDocument) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.documents[doc.ID]; !ok {
		return ErrNotFound
	}
	doc.UpdatedAt = time.Now().UTC()
	m.documents[doc.ID] = *doc
	return nil
}

func (m *MemoryStore) DeleteDocument(_ context.Context, claims models.UserClaims, docID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.documents[docID]
	if !ok {
		return ErrNotFound
	}
	c, ok := m.citizens[d.CitizenID]
	if !ok || !canAccessCitizen(claims, c) {
		return ErrForbidden
	}
	delete(m.documents, docID)
	return nil
}

func (m *MemoryStore) CreateConversation(_ context.Context, conv *models.Conversation) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if conv.ID == "" {
		conv.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	conv.CreatedAt = now
	conv.UpdatedAt = now
	if conv.CollectedAnswers == nil {
		conv.CollectedAnswers = map[string]any{}
	}
	m.conversations[conv.ID] = *conv
	return nil
}

func (m *MemoryStore) GetConversation(_ context.Context, claims models.UserClaims, convID string) (*models.Conversation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	conv, ok := m.conversations[convID]
	if !ok {
		return nil, ErrNotFound
	}
	c, ok := m.citizens[conv.CitizenID]
	if !ok || !canAccessCitizen(claims, c) {
		return nil, ErrForbidden
	}
	cp := conv
	return &cp, nil
}

func (m *MemoryStore) UpdateConversation(_ context.Context, conv *models.Conversation) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.conversations[conv.ID]; !ok {
		return ErrNotFound
	}
	conv.UpdatedAt = time.Now().UTC()
	m.conversations[conv.ID] = *conv
	return nil
}

func (m *MemoryStore) AppendTurn(_ context.Context, turn *models.ConversationTurn) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if turn.ID == "" {
		turn.ID = uuid.NewString()
	}
	if turn.CreatedAt.IsZero() {
		turn.CreatedAt = time.Now().UTC()
	}
	m.turns[turn.ConversationID] = append(m.turns[turn.ConversationID], *turn)
	return nil
}

func (m *MemoryStore) ListTurns(_ context.Context, convID string, limit int) ([]models.ConversationTurn, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	list := m.turns[convID]
	if limit > 0 && len(list) > limit {
		list = list[len(list)-limit:]
	}
	out := make([]models.ConversationTurn, len(list))
	copy(out, list)
	return out, nil
}

func (m *MemoryStore) CreateApplication(_ context.Context, app *models.Application) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if app.ID == "" {
		app.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	app.CreatedAt = now
	app.UpdatedAt = now
	m.applications[app.ID] = *app
	return nil
}

func (m *MemoryStore) ListApplications(_ context.Context, claims models.UserClaims, citizenID, status string) ([]models.Application, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var out []models.Application
	for _, a := range m.applications {
		c, ok := m.citizens[a.CitizenID]
		if !ok || !canAccessCitizen(claims, c) {
			continue
		}
		if citizenID != "" && a.CitizenID != citizenID {
			continue
		}
		if status != "" && a.Status != status {
			continue
		}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

func (m *MemoryStore) GetApplication(_ context.Context, claims models.UserClaims, appID string) (*models.Application, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	a, ok := m.applications[appID]
	if !ok {
		return nil, ErrNotFound
	}
	c, ok := m.citizens[a.CitizenID]
	if !ok || !canAccessCitizen(claims, c) {
		return nil, ErrForbidden
	}
	cp := a
	return &cp, nil
}

func (m *MemoryStore) UpdateApplication(_ context.Context, app *models.Application) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.applications[app.ID]; !ok {
		return ErrNotFound
	}
	app.UpdatedAt = time.Now().UTC()
	m.applications[app.ID] = *app
	return nil
}

func (m *MemoryStore) buildCitizenSummaryLocked(c models.Citizen) models.CitizenSummary {
	var docs []models.CitizenDocument
	docTypeSet := make(map[string]bool)
	verifiedCount := 0

	for _, d := range m.documents {
		if d.CitizenID != c.ID {
			continue
		}
		docs = append(docs, d)
		docTypeSet[d.DocType] = true
		if d.IsVerifiedByUser {
			verifiedCount++
		}
	}

	var docTypes []string
	for dt := range docTypeSet {
		docTypes = append(docTypes, dt)
	}
	sort.Strings(docTypes)

	warnings := ocr.VerifyVaultConsistency(docs, time.Now().UTC())
	return models.CitizenSummary{
		Citizen:             c,
		DocumentCount:       len(docs),
		VerifiedDocCount:    verifiedCount,
		UploadedDocTypes:    docTypes,
		ValidationWarnings:  warnings,
		HighestRiskSeverity: ocr.HighestSeverity(warnings),
	}
}

func canAccessCitizen(claims models.UserClaims, c models.Citizen) bool {
	if claims.Role == "admin" {
		return true
	}
	if c.ManagedByUserID == claims.UserID {
		return true
	}
	// In local dummy-data Citizen Mode, DemoCitizenUserID represents Ramesh Patel.
	if claims.UserID == middleware.DemoCitizenUserID && c.ID == DemoRameshCitizenID {
		return true
	}
	return false
}

func cosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, normA, normB float64
	for i := range a {
		fa := float64(a[i])
		fb := float64(b[i])
		dot += fa * fb
		normA += fa * fa
		normB += fb * fb
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}

func (m *MemoryStore) seedDummyData() {
	now := time.Now().UTC()
	consentAt := now.Add(-48 * time.Hour)

	// 1. Ramesh Patel — Complete, clean Document Vault ready for zero-reupload PM-KISAN voice application.
	m.citizens[DemoRameshCitizenID] = models.Citizen{
		ID:              DemoRameshCitizenID,
		ManagedByUserID: middleware.DemoOperatorUserID,
		FullName:        "Ramesh Patel",
		Phone:           "+919826012345",
		StateCode:       "MP",
		District:        "Sehore",
		PreferredLang:   "hi-IN",
		ConsentGiven:    true,
		ConsentAt:       &consentAt,
		CreatedAt:       now.Add(-48 * time.Hour),
		UpdatedAt:       now,
		ProfileData: map[string]any{
			"full_name":             "Ramesh Patel",
			"father_or_spouse_name": "Hariram Patel",
			"dob":                   "1980-05-14",
			"gender":                "Male",
			"masked_id_number":      "XXXX-XXXX-4821",
			"state_code":            "MP",
			"district":              "Sehore",
			"occupation":            "Farmer",
			"bank_name":             "State Bank of India",
			"account_number":        "30981234567",
			"ifsc_code":             "SBIN0004321",
			"khasra_number":         "142/2",
			"land_area_hectares":    1.4,
			"annual_income_inr":     72000,
		},
		ProfileProvenance: map[string]models.ProvenanceEntry{
			"full_name":          {Source: "vault:aadhaar", SourceDocID: "22222222-2222-2222-2222-222222222201", Confidence: 0.98, Verified: true},
			"masked_id_number":   {Source: "vault:aadhaar", SourceDocID: "22222222-2222-2222-2222-222222222201", Confidence: 0.99, Verified: true},
			"account_number":     {Source: "vault:bank_passbook", SourceDocID: "22222222-2222-2222-2222-222222222202", Confidence: 0.96, Verified: true},
			"ifsc_code":          {Source: "vault:bank_passbook", SourceDocID: "22222222-2222-2222-2222-222222222202", Confidence: 0.97, Verified: true},
			"khasra_number":      {Source: "vault:land_record", SourceDocID: "22222222-2222-2222-2222-222222222203", Confidence: 0.94, Verified: true},
			"land_area_hectares": {Source: "vault:land_record", SourceDocID: "22222222-2222-2222-2222-222222222203", Confidence: 0.92, Verified: true},
		},
	}

	rameshDocs := []models.CitizenDocument{
		{
			ID: "22222222-2222-2222-2222-222222222201", CitizenID: DemoRameshCitizenID, DocType: "aadhaar",
			OriginalFilename: "ramesh_aadhaar.jpg", MimeType: "image/jpeg", StoragePath: "demo/ramesh/aadhaar.jpg",
			OCRStatus: "completed", ImageQuality: "good", IsVerifiedByUser: true,
			ExtractedData:    map[string]any{"full_name": "Ramesh Patel", "father_or_spouse_name": "Hariram Patel", "dob": "1980-05-14", "gender": "Male", "masked_id_number": "XXXX-XXXX-4821", "state_code": "MP", "district": "Sehore"},
			FieldConfidences: map[string]float64{"full_name": 0.98, "dob": 0.97, "masked_id_number": 0.99},
			CreatedAt:        now.Add(-47 * time.Hour), UpdatedAt: now.Add(-47 * time.Hour),
		},
		{
			ID: "22222222-2222-2222-2222-222222222202", CitizenID: DemoRameshCitizenID, DocType: "bank_passbook",
			OriginalFilename: "ramesh_sbi_passbook.jpg", MimeType: "image/jpeg", StoragePath: "demo/ramesh/passbook.jpg",
			OCRStatus: "completed", ImageQuality: "good", IsVerifiedByUser: true,
			ExtractedData:    map[string]any{"full_name": "Ramesh Patel", "bank_name": "State Bank of India", "account_number": "30981234567", "ifsc_code": "SBIN0004321"},
			FieldConfidences: map[string]float64{"full_name": 0.96, "account_number": 0.96, "ifsc_code": 0.97},
			CreatedAt:        now.Add(-46 * time.Hour), UpdatedAt: now.Add(-46 * time.Hour),
		},
		{
			ID: "22222222-2222-2222-2222-222222222203", CitizenID: DemoRameshCitizenID, DocType: "land_record",
			OriginalFilename: "ramesh_khatauni.pdf", MimeType: "application/pdf", StoragePath: "demo/ramesh/khatauni.pdf",
			OCRStatus: "completed", ImageQuality: "good", IsVerifiedByUser: true,
			ExtractedData:    map[string]any{"full_name": "Ramesh Patel", "khasra_number": "142/2", "land_area_hectares": 1.4, "district": "Sehore"},
			FieldConfidences: map[string]float64{"khasra_number": 0.94, "land_area_hectares": 0.92},
			CreatedAt:        now.Add(-45 * time.Hour), UpdatedAt: now.Add(-45 * time.Hour),
		},
		{
			ID: "22222222-2222-2222-2222-222222222204", CitizenID: DemoRameshCitizenID, DocType: "income_certificate",
			OriginalFilename: "ramesh_income_cert.pdf", MimeType: "application/pdf", StoragePath: "demo/ramesh/income.pdf",
			OCRStatus: "completed", ImageQuality: "good", IsVerifiedByUser: true, IssuedAt: "2026-03-10", ExpiresAt: "2027-03-09",
			ExtractedData:    map[string]any{"full_name": "Ramesh Patel", "annual_income_inr": 72000},
			FieldConfidences: map[string]float64{"annual_income_inr": 0.95},
			CreatedAt:        now.Add(-44 * time.Hour), UpdatedAt: now.Add(-44 * time.Hour),
		},
	}
	for _, d := range rameshDocs {
		m.documents[d.ID] = d
	}

	// 2. Sunita Devi — Deliberate Aadhaar vs Bank Passbook name mismatch ("Sunita Devi" vs "Sunita Verma") for CSC risk check demo!
	m.citizens[DemoSunitaCitizenID] = models.Citizen{
		ID:              DemoSunitaCitizenID,
		ManagedByUserID: middleware.DemoOperatorUserID,
		FullName:        "Sunita Devi",
		Phone:           "+919754098765",
		StateCode:       "MP",
		District:        "Bhopal",
		PreferredLang:   "hi-IN",
		ConsentGiven:    true,
		ConsentAt:       &consentAt,
		CreatedAt:       now.Add(-24 * time.Hour),
		UpdatedAt:       now,
		ProfileData: map[string]any{
			"full_name":         "Sunita Devi",
			"dob":               "1994-08-19",
			"gender":            "Female",
			"masked_id_number":  "XXXX-XXXX-9104",
			"state_code":        "MP",
			"district":          "Bhopal",
			"occupation":        "Tailor",
			"annual_income_inr": 96000,
			"bank_name":         "Bank of Baroda",
			"account_number":    "2204010008921",
			"ifsc_code":         "BARB0BHOPAL",
		},
		ProfileProvenance: map[string]models.ProvenanceEntry{
			"full_name":         {Source: "vault:aadhaar", Confidence: 0.97, Verified: true},
			"annual_income_inr": {Source: "vault:income_certificate", Confidence: 0.93, Verified: true},
		},
	}
	sunitaDocs := []models.CitizenDocument{
		{
			ID: "22222222-2222-2222-2222-222222222205", CitizenID: DemoSunitaCitizenID, DocType: "aadhaar",
			OriginalFilename: "sunita_aadhaar.jpg", MimeType: "image/jpeg", StoragePath: "demo/sunita/aadhaar.jpg",
			OCRStatus: "completed", ImageQuality: "good", IsVerifiedByUser: true,
			ExtractedData:    map[string]any{"full_name": "Sunita Devi", "dob": "1994-08-19", "gender": "Female", "masked_id_number": "XXXX-XXXX-9104", "state_code": "MP", "district": "Bhopal"},
			FieldConfidences: map[string]float64{"full_name": 0.97},
			CreatedAt:        now.Add(-23 * time.Hour), UpdatedAt: now.Add(-23 * time.Hour),
		},
		{
			ID: "22222222-2222-2222-2222-222222222206", CitizenID: DemoSunitaCitizenID, DocType: "bank_passbook",
			OriginalFilename: "sunita_passbook.jpg", MimeType: "image/jpeg", StoragePath: "demo/sunita/passbook.jpg",
			OCRStatus: "completed", ImageQuality: "good", IsVerifiedByUser: false,
			ExtractedData:    map[string]any{"full_name": "Sunita Verma", "bank_name": "Bank of Baroda", "account_number": "2204010008921", "ifsc_code": "BARB0BHOPAL"},
			FieldConfidences: map[string]float64{"full_name": 0.92, "ifsc_code": 0.95},
			CreatedAt:        now.Add(-22 * time.Hour), UpdatedAt: now.Add(-22 * time.Hour),
		},
		{
			ID: "22222222-2222-2222-2222-222222222207", CitizenID: DemoSunitaCitizenID, DocType: "income_certificate",
			OriginalFilename: "sunita_income.pdf", MimeType: "application/pdf", StoragePath: "demo/sunita/income.pdf",
			OCRStatus: "completed", ImageQuality: "good", IsVerifiedByUser: true, IssuedAt: "2026-04-01", ExpiresAt: "2027-03-31",
			ExtractedData:    map[string]any{"full_name": "Sunita Devi", "annual_income_inr": 96000},
			FieldConfidences: map[string]float64{"annual_income_inr": 0.93},
			CreatedAt:        now.Add(-21 * time.Hour), UpdatedAt: now.Add(-21 * time.Hour),
		},
	}
	for _, d := range sunitaDocs {
		m.documents[d.ID] = d
	}

	// 3. Mohan Verma — Deliberate expired Income Certificate warning for CSC pre-check demo!
	m.citizens[DemoMohanCitizenID] = models.Citizen{
		ID:              DemoMohanCitizenID,
		ManagedByUserID: middleware.DemoOperatorUserID,
		FullName:        "Mohan Verma",
		Phone:           "+919415044321",
		StateCode:       "UP",
		District:        "Lucknow",
		PreferredLang:   "hi-IN",
		ConsentGiven:    true,
		ConsentAt:       &consentAt,
		CreatedAt:       now.Add(-12 * time.Hour),
		UpdatedAt:       now,
		ProfileData: map[string]any{
			"full_name":         "Mohan Verma",
			"dob":               "1988-02-11",
			"gender":            "Male",
			"masked_id_number":  "XXXX-XXXX-3379",
			"state_code":        "UP",
			"district":          "Lucknow",
			"occupation":        "Construction Worker",
			"annual_income_inr": 84000,
			"ration_card_number": "UP-LKO-441920",
		},
		ProfileProvenance: map[string]models.ProvenanceEntry{
			"full_name": {Source: "vault:aadhaar", Confidence: 0.96, Verified: true},
		},
	}
	mohanDocs := []models.CitizenDocument{
		{
			ID: "22222222-2222-2222-2222-222222222208", CitizenID: DemoMohanCitizenID, DocType: "aadhaar",
			OriginalFilename: "mohan_aadhaar.jpg", MimeType: "image/jpeg", StoragePath: "demo/mohan/aadhaar.jpg",
			OCRStatus: "completed", ImageQuality: "good", IsVerifiedByUser: true,
			ExtractedData:    map[string]any{"full_name": "Mohan Verma", "dob": "1988-02-11", "gender": "Male", "masked_id_number": "XXXX-XXXX-3379", "state_code": "UP", "district": "Lucknow"},
			FieldConfidences: map[string]float64{"full_name": 0.96},
			CreatedAt:        now.Add(-11 * time.Hour), UpdatedAt: now.Add(-11 * time.Hour),
		},
		{
			ID: "22222222-2222-2222-2222-222222222209", CitizenID: DemoMohanCitizenID, DocType: "income_certificate",
			OriginalFilename: "mohan_income_expired.pdf", MimeType: "application/pdf", StoragePath: "demo/mohan/income_expired.pdf",
			OCRStatus: "completed", ImageQuality: "good", IsVerifiedByUser: false, IssuedAt: "2024-01-15", ExpiresAt: "2025-01-14",
			ExtractedData:    map[string]any{"full_name": "Mohan Verma", "annual_income_inr": 84000},
			FieldConfidences: map[string]float64{"annual_income_inr": 0.91},
			CreatedAt:        now.Add(-10 * time.Hour), UpdatedAt: now.Add(-10 * time.Hour),
		},
	}
	for _, d := range mohanDocs {
		m.documents[d.ID] = d
	}
}
