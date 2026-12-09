package store

import (
	"context"
	"math"
	"regexp"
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
	// DemoPriyaCitizenID is a synthetic student & DPIIT-startup test citizen for scholarships/startup forms.
	DemoPriyaCitizenID = "11111111-1111-1111-1111-111111111104"
)

type chunkEntry struct {
	chunk    models.SchemeChunk
	tokenLen int
}

type tokenPosting struct {
	slug     string
	chunkPos int
	tf       int
}

var bm25TokenRe = regexp.MustCompile(`[\p{L}\p{N}-]{2,}`)

// MemoryStore implements Store in memory with a hybrid BM25 inverted index + vector
// cosine similarity engine capable of indexing 2,000+ real MyScheme records in milliseconds.
type MemoryStore struct {
	mu            sync.RWMutex
	schemes       map[string]models.Scheme
	chunksBySlug  map[string][]chunkEntry
	invertedIndex map[string][]tokenPosting
	totalChunks   int
	totalTokenLen int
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
		chunksBySlug:  make(map[string][]chunkEntry),
		invertedIndex: make(map[string][]tokenPosting),
		citizens:      make(map[string]models.Citizen),
		documents:     make(map[string]models.CitizenDocument),
		conversations: make(map[string]models.Conversation),
		turns:         make(map[string][]models.ConversationTurn),
		applications:  make(map[string]models.Application),
	}
	s.seedDummyData()
	return s
}

func (m *MemoryStore) Mode() string { return "memory-myscheme-rag" }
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

	// Remove previous chunks' token lengths if overwriting an existing scheme.
	if oldEntries, existed := m.chunksBySlug[scheme.Slug]; existed {
		for _, oe := range oldEntries {
			m.totalChunks--
			m.totalTokenLen -= oe.tokenLen
		}
	}

	m.schemes[scheme.Slug] = *scheme

	entries := make([]chunkEntry, len(chunks))
	for i, c := range chunks {
		if c.ID == "" {
			c.ID = uuid.NewString()
		}
		c.SchemeID = scheme.ID
		toks := extractLexicalTokens(c.Content + " " + c.SchemeNameEn + " " + c.SchemeNameHi)
		entries[i] = chunkEntry{chunk: c, tokenLen: len(toks)}
		m.totalChunks++
		m.totalTokenLen += len(toks)

		tfMap := make(map[string]int, len(toks))
		for _, t := range toks {
			tfMap[t]++
		}
		for term, tf := range tfMap {
			m.invertedIndex[term] = append(m.invertedIndex[term], tokenPosting{
				slug:     scheme.Slug,
				chunkPos: i,
				tf:       tf,
			})
		}
	}
	m.chunksBySlug[scheme.Slug] = entries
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
			blob := strings.ToLower(sc.Slug + " " + sc.NameEn + " " + sc.NameHi + " " + sc.BenefitSummaryEn + " " + sc.Category + " " + sc.Ministry)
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

// SearchSchemeChunks performs hybrid BM25 lexical + dense vector cosine retrieval
// across all ingested schemes, returning calibrated relevance scores in [0, 1].
func (m *MemoryStore) SearchSchemeChunks(_ context.Context, queryText string, queryVec []float32, stateCode, schemeSlug string, limit int) ([]models.SchemeChunk, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if limit <= 0 {
		limit = 8
	}
	st := strings.ToUpper(strings.TrimSpace(stateCode))

	type chunkKey struct {
		slug string
		pos  int
	}

	// If explicit schemeSlug is targeted, score all its chunks directly.
	if schemeSlug != "" {
		entries, ok := m.chunksBySlug[schemeSlug]
		if !ok {
			return nil, nil
		}
		qTokens := uniqueMeaningfulTokens(queryText)
		var scored []models.SchemeChunk
		for _, e := range entries {
			vecSim := cosineSimilarity(queryVec, e.chunk.Embedding)
			lexCov := tokenCoverage(qTokens, e.chunk.Content)
			cp := e.chunk
			cp.Similarity = math.Min(1.0, 0.55*vecSim+0.45*lexCov+0.15)
			scored = append(scored, cp)
		}
		sort.Slice(scored, func(i, j int) bool { return scored[i].Similarity > scored[j].Similarity })
		if len(scored) > limit {
			scored = scored[:limit]
		}
		return scored, nil
	}

	// Fast BM25 inverted-index candidate generation across all 2,000+ schemes.
	qTokens := uniqueMeaningfulTokens(queryText)
	if len(qTokens) == 0 {
		return nil, nil
	}

	avgLen := 180.0
	if m.totalChunks > 0 {
		avgLen = float64(m.totalTokenLen) / float64(m.totalChunks)
	}
	nDocs := math.Max(1.0, float64(m.totalChunks))

	bm25Scores := make(map[chunkKey]float64)
	matchedTermsCount := make(map[chunkKey]int)

	for _, term := range qTokens {
		postings := m.invertedIndex[term]
		if len(postings) == 0 {
			continue
		}
		df := float64(len(postings))
		idf := math.Log(1.0 + (nDocs-df+0.5)/(df+0.5))

		for _, p := range postings {
			sc := m.schemes[p.slug]
			if !sc.IsActive {
				continue
			}
			if st != "" && st != "ALL" && sc.StateCode != "ALL" && sc.StateCode != st {
				continue
			}
			entries := m.chunksBySlug[p.slug]
			if p.chunkPos >= len(entries) {
				continue
			}
			docLen := math.Max(1.0, float64(entries[p.chunkPos].tokenLen))
			tf := float64(p.tf)
			k1, b := 1.5, 0.75
			score := idf * ((tf * (k1 + 1.0)) / (tf + k1*(1.0-b+b*(docLen/avgLen))))

			key := chunkKey{slug: p.slug, pos: p.chunkPos}
			bm25Scores[key] += score
			matchedTermsCount[key]++
		}
	}

	if len(bm25Scores) == 0 {
		return nil, nil
	}

	// Score broader candidate pool via calibrated saturated BM25 + Cosine Vector + RRF + State affinity.
	type cand struct {
		key    chunkKey
		bm25   float64
		vecSim float64
		hybrid float64
	}
	cands := make([]cand, 0, len(bm25Scores))
	for k, sc := range bm25Scores {
		cands = append(cands, cand{key: k, bm25: sc})
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].bm25 > cands[j].bm25 })
	if len(cands) > 250 {
		cands = cands[:250]
	}

	// Assign BM25 ranks and compute dense vector similarity for RRF fusion.
	vecOrder := make([]int, len(cands))
	for i := range cands {
		entries := m.chunksBySlug[cands[i].key.slug]
		cands[i].vecSim = cosineSimilarity(queryVec, entries[cands[i].key.pos].chunk.Embedding)
		vecOrder[i] = i
	}
	sort.Slice(vecOrder, func(a, b int) bool {
		return cands[vecOrder[a]].vecSim > cands[vecOrder[b]].vecSim
	})
	vecRank := make([]int, len(cands))
	for rankIdx, origIdx := range vecOrder {
		vecRank[origIdx] = rankIdx + 1
	}

	for i := range cands {
		c := &cands[i]
		entries := m.chunksBySlug[c.key.slug]
		e := entries[c.key.pos]
		sc := m.schemes[c.key.slug]

		// Smooth length-independent saturation prevents 1-word accidental hits ("bhopal") from hitting 1.0.
		satBM25 := c.bm25 / (c.bm25 + 8.0)
		rrf := (1.0/float64(30+i+1) + 1.0/float64(30+vecRank[i])) * 15.5
		if rrf > 1.0 {
			rrf = 1.0
		}
		cov := float64(matchedTermsCount[c.key]) / float64(len(qTokens))
		titleTagCov := tokenCoverage(qTokens, sc.NameEn+" "+sc.Slug+" "+sc.Category)

		hybrid := (0.30 * rrf) + (0.28 * satBM25) + (0.24 * titleTagCov) + (0.10 * cov) + (0.08 * c.vecSim)
		if st != "" && st != "ALL" && sc.StateCode == st {
			hybrid += 0.04
		}
		if hybrid > 1.0 {
			hybrid = 1.0
		}
		c.hybrid = hybrid
		_ = e
	}

	sort.Slice(cands, func(i, j int) bool { return cands[i].hybrid > cands[j].hybrid })

	// Per-scheme diversity cap prevents 1 scheme from flooding all top-K slots in open search.
	maxPerScheme := 2
	if limit < 4 {
		maxPerScheme = 1
	}
	schemeCounts := make(map[string]int, limit)
	var results []models.SchemeChunk
	var overflow []models.SchemeChunk

	for _, c := range cands {
		e := m.chunksBySlug[c.key.slug][c.key.pos]
		cp := e.chunk
		cp.Similarity = c.hybrid
		if schemeCounts[c.key.slug] < maxPerScheme {
			schemeCounts[c.key.slug]++
			results = append(results, cp)
			if len(results) >= limit {
				break
			}
		} else {
			overflow = append(overflow, cp)
		}
	}
	for i := 0; len(results) < limit && i < len(overflow); i++ {
		results = append(results, overflow[i])
	}
	return results, nil
}

func extractLexicalTokens(text string) []string {
	matches := bm25TokenRe.FindAllString(strings.ToLower(text), -1)
	out := make([]string, 0, len(matches))
	for _, tok := range matches {
		if strings.Contains(tok, "-") {
			if !isStopWord(tok) {
				out = append(out, tok)
			}
			for _, sub := range strings.Split(tok, "-") {
				if len(sub) >= 2 && !isStopWord(sub) {
					out = append(out, sub)
				}
			}
			continue
		}
		if isStopWord(tok) {
			continue
		}
		out = append(out, tok)
	}
	return out
}

func uniqueMeaningfulTokens(text string) []string {
	toks := extractLexicalTokens(text)
	seen := make(map[string]bool, len(toks))
	out := make([]string, 0, len(toks))
	for _, t := range toks {
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

func tokenCoverage(qTokens []string, content string) float64 {
	if len(qTokens) == 0 {
		return 0
	}
	low := strings.ToLower(content)
	hits := 0
	for _, t := range qTokens {
		if strings.Contains(low, t) {
			hits++
		}
	}
	return float64(hits) / float64(len(qTokens))
}

func isStopWord(t string) bool {
	switch t {
	case "the", "and", "for", "with", "that", "this", "from", "are", "was", "have", "has",
		"will", "can", "you", "your", "any", "all", "under", "into", "not", "who", "what",
		"how", "why", "when", "where", "which", "tell", "about", "please", "want", "need",
		"give", "fill", "apply", "form", "scheme", "schemes", "yojana", "today", "now",
		"ke", "liye", "kar", "karna", "karo", "bhar", "batao", "hai", "hain", "mein", "ka", "ki", "ko", "se", "aur",
		"do", "de", "mera", "meri", "mere", "mujhe", "hum", "aap", "kya", "kaise", "kaun", "kitna",
		"user", "query", "state", "occupation", "gender", "section", "level", "overview", "benefits",
		"का", "के", "की", "को", "से", "में", "है", "हैं", "और", "पर", "लिए", "कर", "करो", "करना", "भर", "दो", "फॉर्म", "योजना":
		return true
	default:
		return false
	}
}

func (m *MemoryStore) CreateCitizen(_ context.Context, claims models.UserClaims, citizen *models.Citizen) error {
	if claims.Role != "admin" {
		if claims.UserID == "" || (citizen.ManagedByUserID != "" && citizen.ManagedByUserID != claims.UserID) {
			return ErrForbidden
		}
		citizen.ManagedByUserID = claims.UserID
	} else if citizen.ManagedByUserID == "" {
		citizen.ManagedByUserID = claims.UserID
	}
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
	m.citizens[citizen.ID] = cloneCitizen(*citizen)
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

func (m *MemoryStore) GetCitizenByPhone(_ context.Context, phone string) (*models.CitizenSummary, error) {
	p := strings.TrimSpace(phone)
	if p == "" {
		return nil, ErrNotFound
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, c := range m.citizens {
		if c.Phone == p {
			summary := m.buildCitizenSummaryLocked(c)
			return &summary, nil
		}
	}
	return nil, ErrNotFound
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
	if claims.Role != "admin" {
		citizen.ManagedByUserID = existing.ManagedByUserID
	}
	citizen.UpdatedAt = time.Now().UTC()
	m.citizens[citizen.ID] = cloneCitizen(*citizen)
	return nil
}

func (m *MemoryStore) DeleteCitizen(_ context.Context, claims models.UserClaims, citizenID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.citizens[citizenID]
	if !ok {
		return ErrNotFound
	}
	if !canAccessCitizen(claims, existing) {
		return ErrForbidden
	}
	delete(m.citizens, citizenID)

	for docID, d := range m.documents {
		if d.CitizenID == citizenID {
			delete(m.documents, docID)
		}
	}
	for convID, cv := range m.conversations {
		if cv.CitizenID == citizenID {
			delete(m.conversations, convID)
			delete(m.turns, convID)
		}
	}
	for appID, app := range m.applications {
		if app.CitizenID == citizenID {
			delete(m.applications, appID)
		}
	}
	return nil
}

func (m *MemoryStore) CreateDocument(_ context.Context, claims models.UserClaims, doc *models.CitizenDocument) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.citizens[doc.CitizenID]
	if !ok {
		return ErrNotFound
	}
	if !canAccessCitizen(claims, c) {
		return ErrForbidden
	}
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

func (m *MemoryStore) UpdateDocument(_ context.Context, claims models.UserClaims, doc *models.CitizenDocument) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.documents[doc.ID]
	if !ok {
		return ErrNotFound
	}
	c, ok := m.citizens[existing.CitizenID]
	if !ok || !canAccessCitizen(claims, c) {
		return ErrForbidden
	}
	doc.CitizenID = existing.CitizenID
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

func (m *MemoryStore) CreateConversation(_ context.Context, claims models.UserClaims, conv *models.Conversation) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.citizens[conv.CitizenID]
	if !ok {
		return ErrNotFound
	}
	if !canAccessCitizen(claims, c) {
		return ErrForbidden
	}
	if claims.Role != "admin" {
		if claims.UserID == "" || (conv.InitiatedByUserID != "" && conv.InitiatedByUserID != claims.UserID) {
			return ErrForbidden
		}
		conv.InitiatedByUserID = claims.UserID
	} else if conv.InitiatedByUserID == "" {
		conv.InitiatedByUserID = claims.UserID
	}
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

func (m *MemoryStore) UpdateConversation(_ context.Context, claims models.UserClaims, conv *models.Conversation) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.conversations[conv.ID]
	if !ok {
		return ErrNotFound
	}
	c, ok := m.citizens[existing.CitizenID]
	if !ok || !canAccessCitizen(claims, c) {
		return ErrForbidden
	}
	conv.CitizenID = existing.CitizenID
	conv.InitiatedByUserID = existing.InitiatedByUserID
	conv.UpdatedAt = time.Now().UTC()
	m.conversations[conv.ID] = *conv
	return nil
}

func (m *MemoryStore) AppendTurn(_ context.Context, claims models.UserClaims, turn *models.ConversationTurn) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	conv, ok := m.conversations[turn.ConversationID]
	if !ok {
		return ErrNotFound
	}
	c, ok := m.citizens[conv.CitizenID]
	if !ok || !canAccessCitizen(claims, c) {
		return ErrForbidden
	}
	if turn.ID == "" {
		turn.ID = uuid.NewString()
	}
	if turn.CreatedAt.IsZero() {
		turn.CreatedAt = time.Now().UTC()
	}
	m.turns[turn.ConversationID] = append(m.turns[turn.ConversationID], *turn)
	return nil
}

func (m *MemoryStore) ListTurns(_ context.Context, claims models.UserClaims, convID string, limit int) ([]models.ConversationTurn, error) {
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
	list := m.turns[convID]
	if limit > 0 && len(list) > limit {
		list = list[len(list)-limit:]
	}
	out := make([]models.ConversationTurn, len(list))
	copy(out, list)
	return out, nil
}

func (m *MemoryStore) CreateApplication(_ context.Context, claims models.UserClaims, app *models.Application) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.citizens[app.CitizenID]
	if !ok {
		return ErrNotFound
	}
	if !canAccessCitizen(claims, c) {
		return ErrForbidden
	}
	if claims.Role != "admin" {
		if claims.UserID == "" || (app.CreatedByUserID != "" && app.CreatedByUserID != claims.UserID) {
			return ErrForbidden
		}
		app.CreatedByUserID = claims.UserID
	} else if app.CreatedByUserID == "" {
		app.CreatedByUserID = claims.UserID
	}
	if app.ID == "" {
		app.ID = uuid.NewString()
	}
	if app.PortalState == "" {
		if app.Status == "ready" {
			app.PortalState = "READY_TO_APPLY"
		} else {
			app.PortalState = "DRAFT"
		}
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

func (m *MemoryStore) UpdateApplication(_ context.Context, claims models.UserClaims, app *models.Application) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.applications[app.ID]
	if !ok {
		return ErrNotFound
	}
	c, ok := m.citizens[existing.CitizenID]
	if !ok || !canAccessCitizen(claims, c) {
		return ErrForbidden
	}
	app.CitizenID = existing.CitizenID
	app.CreatedByUserID = existing.CreatedByUserID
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
		Citizen:             cloneCitizen(c),
		DocumentCount:       len(docs),
		VerifiedDocCount:    verifiedCount,
		UploadedDocTypes:    docTypes,
		ValidationWarnings:  warnings,
		HighestRiskSeverity: ocr.HighestSeverity(warnings),
	}
}

func cloneCitizen(c models.Citizen) models.Citizen {
	out := c
	if c.ProfileData != nil {
		out.ProfileData = make(map[string]any, len(c.ProfileData))
		for k, v := range c.ProfileData {
			out.ProfileData[k] = v
		}
	}
	if c.ProfileProvenance != nil {
		out.ProfileProvenance = make(map[string]models.ProvenanceEntry, len(c.ProfileProvenance))
		for k, v := range c.ProfileProvenance {
			out.ProfileProvenance[k] = v
		}
	}
	return out
}

func canAccessCitizen(claims models.UserClaims, c models.Citizen) bool {
	if claims.Role == "admin" {
		return true
	}
	if c.ManagedByUserID == claims.UserID {
		return true
	}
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
			"full_name":                        "Ramesh Patel",
			"father_or_spouse_name":            "Hariram Patel",
			"dob":                              "1980-05-14",
			"gender":                           "Male",
			"email":                            "ramesh.patel.demo@jansahayak.example.in",
			"masked_id_number":                 "XXXX-XXXX-4821",
			"pan_masked":                       "ABCDE1234F",
			"voter_id":                         "MP/14/189/442190",
			"state_code":                       "MP",
			"district":                         "Sehore",
			"sub_district":                     "Ichhawar",
			"block":                            "Ichhawar Block",
			"village":                          "Kheri",
			"pin_code":                         "466115",
			"urban_rural":                      "Rural",
			"residential_address":              "House 42, Ward 3, Village Kheri, Ichhawar, Sehore, MP - 466115",
			"nationality":                      "Indian",
			"marital_status":                   "Married",
			"caste_category":                   "OBC",
			"social_category":                  "OBC",
			"occupation":                       "Farmer",
			"bank_name":                        "State Bank of India",
			"bank_branch":                      "Ichhawar Main Branch",
			"account_number":                   "30981234567",
			"ifsc_code":                        "SBIN0004321",
			"ownership_type":                   "Joint",
			"co_owner_name":                    "Sunita Patel",
			"khasra_number":                    "142/2",
			"land_area_hectares":               1.4,
			"annual_income_inr":                72000,
			"family_income_inr":                72000,
			"family_members_count":             4,
			"ration_card_number":               "MP-SEH-2308419",
			"ration_card_type":                 "Priority Household (BPL)",
			"bpl_card_number":                  "BPL-MP-230841",
			"samagra_id":                       "104829312",
			"lpg_consumer_id":                  "170042881920",
			"epfo_member":                      false,
			"esic_member":                      false,
			"eshram_uan":                       "100482910384",
			"trade_category":                   "Carpenter (Badhai)",
			"business_name":                    "Patel Agro & Kirana Kendra",
			"business_activity_status":         "New",
			"passed_class_8":                   true,
			"edp_training_completed":           true,
			"business_nature":                  "Trading",
			"applicant_constitution":           "Proprietorship",
			"ex_serviceman_or_ph":              false,
			"ner_hilly_region":                 false,
			"mudra_tarun_repaid":               false,
			"is_split_reconstruction":          false,
			"estimated_project_cost_inr":       150000,
			"own_contribution_inr":             25000,
			"requested_loan_amount_inr":        10000,
			"kcc_facility_type":                "KCC Crop Loan",
			"aif_purpose":                      "Setting Up Storage Infrastructure",
			"highest_qualification":            "10th Pass",
			"institution_name":                 "Govt Excellence School Ichhawar",
			"course_name":                      "Polytechnic Diploma",
			"pucca_house":                      false,
		},
		ProfileProvenance: map[string]models.ProvenanceEntry{
			"full_name":                  {Source: "vault:aadhaar", SourceDocID: "22222222-2222-2222-2222-222222222201", Confidence: 0.98, Verified: true},
			"masked_id_number":           {Source: "vault:aadhaar", SourceDocID: "22222222-2222-2222-2222-222222222201", Confidence: 0.99, Verified: true},
			"account_number":             {Source: "vault:bank_passbook", SourceDocID: "22222222-2222-2222-2222-222222222202", Confidence: 0.96, Verified: true},
			"ifsc_code":                  {Source: "vault:bank_passbook", SourceDocID: "22222222-2222-2222-2222-222222222202", Confidence: 0.97, Verified: true},
			"khasra_number":              {Source: "vault:land_record", SourceDocID: "22222222-2222-2222-2222-222222222203", Confidence: 0.94, Verified: true},
			"land_area_hectares":         {Source: "vault:land_record", SourceDocID: "22222222-2222-2222-2222-222222222203", Confidence: 0.92, Verified: true},
			"annual_income_inr":          {Source: "vault:income_certificate", SourceDocID: "22222222-2222-2222-2222-222222222204", Confidence: 0.95, Verified: true},
			"business_activity_status":   {Source: "user_profile.demo_verified", Confidence: 0.96, Verified: true},
			"passed_class_8":             {Source: "user_profile.demo_verified", Confidence: 0.96, Verified: true},
			"edp_training_completed":     {Source: "user_profile.demo_verified", Confidence: 0.96, Verified: true},
			"business_nature":            {Source: "user_profile.demo_verified", Confidence: 0.96, Verified: true},
			"applicant_constitution":     {Source: "user_profile.demo_verified", Confidence: 0.96, Verified: true},
			"estimated_project_cost_inr": {Source: "user_profile.demo_verified", Confidence: 0.96, Verified: true},
			"own_contribution_inr":       {Source: "user_profile.demo_verified", Confidence: 0.96, Verified: true},
			"requested_loan_amount_inr":  {Source: "user_profile.demo_verified", Confidence: 0.96, Verified: true},
			"ration_card_number":         {Source: "user_profile.demo_verified", Confidence: 0.96, Verified: true},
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
			"full_name":                  "Sunita Devi",
			"father_or_spouse_name":      "Rajeshwar Prasad",
			"dob":                        "1994-08-19",
			"gender":                     "Female",
			"email":                      "sunita.devi.demo@jansahayak.example.in",
			"masked_id_number":           "XXXX-XXXX-9104",
			"state_code":                 "MP",
			"district":                   "Bhopal",
			"pin_code":                   "462001",
			"urban_rural":                "Urban",
			"residential_address":        "Ward 18, Jahangirabad, Bhopal, MP - 462001",
			"social_category":            "General",
			"caste_category":             "General",
			"occupation":                 "Tailor",
			"trade_category":             "Tailor (Darzi)",
			"business_name":              "Sunita Ladies Tailoring & Boutique",
			"business_activity_status":   "Existing",
			"passed_class_8":             true,
			"edp_training_completed":     true,
			"business_nature":            "Service",
			"applicant_constitution":     "Individual",
			"ex_serviceman_or_ph":        false,
			"ner_hilly_region":           false,
			"mudra_tarun_repaid":         false,
			"estimated_project_cost_inr": 80000,
			"own_contribution_inr":       10000,
			"requested_loan_amount_inr":  10000,
			"ration_card_number":         "MP-BPL-774120",
			"epfo_member":                false,
			"esic_member":                false,
			"annual_income_inr":          96000,
			"bank_name":                  "Bank of Baroda",
			"account_number":             "2204010008921",
			"ifsc_code":                  "BARB0BHOPAL",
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
			"full_name":                  "Mohan Verma",
			"father_or_spouse_name":      "Kailash Verma",
			"dob":                        "1988-02-11",
			"gender":                     "Male",
			"email":                      "mohan.verma.demo@jansahayak.example.in",
			"masked_id_number":           "XXXX-XXXX-3379",
			"state_code":                 "UP",
			"district":                   "Lucknow",
			"pin_code":                   "226001",
			"urban_rural":                "Urban",
			"residential_address":        "Sector 4, Alambagh, Lucknow, UP - 226001",
			"social_category":            "SC",
			"caste_category":             "SC",
			"occupation":                 "Construction Worker",
			"trade_category":             "Mason (Rajmistri)",
			"business_activity_status":   "Existing",
			"business_nature":            "Service",
			"applicant_constitution":     "Individual",
			"requested_loan_amount_inr":  10000,
			"epfo_member":                false,
			"esic_member":                false,
			"annual_income_inr":          84000,
			"ration_card_number":         "UP-LKO-441920",
			"bank_name":                  "Punjab National Bank",
			"account_number":             "041200010928374",
			"ifsc_code":                  "PUNB0041200",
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

	m.citizens[DemoPriyaCitizenID] = models.Citizen{
		ID:              DemoPriyaCitizenID,
		ManagedByUserID: middleware.DemoOperatorUserID,
		FullName:        "Priya Sharma",
		Phone:           "+919981234567",
		StateCode:       "MP",
		District:        "Indore",
		PreferredLang:   "en-IN",
		ConsentGiven:    true,
		ConsentAt:       &consentAt,
		CreatedAt:       now.Add(-6 * time.Hour),
		UpdatedAt:       now,
		ProfileData: map[string]any{
			"full_name":                  "Priya Sharma",
			"father_or_spouse_name":      "Suresh Sharma",
			"dob":                        "2001-11-22",
			"gender":                     "Female",
			"email":                      "priya.sharma.demo@jansahayak.example.in",
			"masked_id_number":           "XXXX-XXXX-6652",
			"pan_masked":                 "PQRST5678M",
			"state_code":                 "MP",
			"district":                   "Indore",
			"pin_code":                   "452001",
			"urban_rural":                "Urban",
			"residential_address":        "214 Vijay Nagar, Indore, MP - 452001",
			"social_category":            "General",
			"caste_category":             "General",
			"occupation":                 "Startup Founder & Postgraduate Student",
			"business_name":              "Narmada AgriTech Pvt Ltd",
			"business_activity_status":   "New",
			"passed_class_8":             true,
			"edp_training_completed":     true,
			"business_nature":            "Service",
			"applicant_constitution":     "Non-Individual",
			"startup_entity_type":        "Private Limited Company",
			"incorporation_date":         "2024-06-15",
			"startup_funding_purpose":    "Prototype",
			"is_split_reconstruction":    false,
			"ex_serviceman_or_ph":        false,
			"ner_hilly_region":           false,
			"mudra_tarun_repaid":         false,
			"estimated_project_cost_inr": 500000,
			"own_contribution_inr":       100000,
			"requested_loan_amount_inr":  400000,
			"highest_qualification":      "B.Tech",
			"institution_name":           "SGSITS Indore",
			"course_name":                "M.Tech AI & Robotics",
			"otr_id":                     "240911004812",
			"epfo_member":                false,
			"esic_member":                false,
			"ration_card_number":         "MP-IND-991042",
			"annual_income_inr":          180000,
			"bank_name":                  "HDFC Bank",
			"account_number":             "50100492817263",
			"ifsc_code":                  "HDFC0000438",
		},
		ProfileProvenance: map[string]models.ProvenanceEntry{
			"full_name":               {Source: "vault:aadhaar", SourceDocID: "22222222-2222-2222-2222-222222222210", Confidence: 0.99, Verified: true},
			"startup_entity_type":     {Source: "user_profile.demo_verified", Confidence: 0.96, Verified: true},
			"incorporation_date":      {Source: "user_profile.demo_verified", Confidence: 0.96, Verified: true},
			"startup_funding_purpose": {Source: "user_profile.demo_verified", Confidence: 0.96, Verified: true},
			"account_number":          {Source: "vault:bank_passbook", SourceDocID: "22222222-2222-2222-2222-222222222211", Confidence: 0.97, Verified: true},
			"ifsc_code":               {Source: "vault:bank_passbook", SourceDocID: "22222222-2222-2222-2222-222222222211", Confidence: 0.97, Verified: true},
		},
	}
	priyaDocs := []models.CitizenDocument{
		{
			ID: "22222222-2222-2222-2222-222222222210", CitizenID: DemoPriyaCitizenID, DocType: "aadhaar",
			OriginalFilename: "priya_aadhaar.jpg", MimeType: "image/jpeg", StoragePath: "demo/priya/aadhaar.jpg",
			OCRStatus: "completed", ImageQuality: "good", IsVerifiedByUser: true,
			ExtractedData:    map[string]any{"full_name": "Priya Sharma", "father_or_spouse_name": "Suresh Sharma", "dob": "2001-11-22", "gender": "Female", "masked_id_number": "XXXX-XXXX-6652", "state_code": "MP", "district": "Indore"},
			FieldConfidences: map[string]float64{"full_name": 0.99, "dob": 0.98},
			CreatedAt:        now.Add(-5 * time.Hour), UpdatedAt: now.Add(-5 * time.Hour),
		},
		{
			ID: "22222222-2222-2222-2222-222222222211", CitizenID: DemoPriyaCitizenID, DocType: "bank_passbook",
			OriginalFilename: "priya_hdfc_passbook.pdf", MimeType: "application/pdf", StoragePath: "demo/priya/passbook.pdf",
			OCRStatus: "completed", ImageQuality: "good", IsVerifiedByUser: true,
			ExtractedData:    map[string]any{"full_name": "Priya Sharma", "bank_name": "HDFC Bank", "account_number": "50100492817263", "ifsc_code": "HDFC0000438"},
			FieldConfidences: map[string]float64{"account_number": 0.97, "ifsc_code": 0.97},
			CreatedAt:        now.Add(-5 * time.Hour), UpdatedAt: now.Add(-5 * time.Hour),
		},
	}
	for _, d := range priyaDocs {
		m.documents[d.ID] = d
	}
}
