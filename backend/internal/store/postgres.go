package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/ocr"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
	pgxvector "github.com/pgvector/pgvector-go/pgx"
)

// PostgresStore implements Store backed by Supabase PostgreSQL and pgvector.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore opens a pgx connection pool and registers pgvector types on every connection.
func NewPostgresStore(ctx context.Context, databaseURL string) (*PostgresStore, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		return pgxvector.RegisterTypes(ctx, conn)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect pgxpool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &PostgresStore{pool: pool}, nil
}

func (p *PostgresStore) Mode() string                  { return "supabase-postgres" }
func (p *PostgresStore) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }
func (p *PostgresStore) Close()                         { p.pool.Close() }

func (p *PostgresStore) UpsertSchemeAndChunks(ctx context.Context, scheme *models.Scheme, chunks []models.SchemeChunk) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	reqDocsJSON, _ := json.Marshal(scheme.RequiredDocs)
	formSchemaJSON, _ := json.Marshal(scheme.FormSchema)
	rulesJSON, _ := json.Marshal(scheme.EligibilityRules)

	var schemeID string
	err = tx.QueryRow(ctx, `
		INSERT INTO schemes (
			slug, name_en, name_hi, ministry, level, state_code, category,
			benefit_summary_en, benefit_summary_hi, required_docs, form_schema,
			eligibility_rules, source_url, is_active, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,NOW())
		ON CONFLICT (slug) DO UPDATE SET
			name_en = EXCLUDED.name_en,
			name_hi = EXCLUDED.name_hi,
			ministry = EXCLUDED.ministry,
			level = EXCLUDED.level,
			state_code = EXCLUDED.state_code,
			category = EXCLUDED.category,
			benefit_summary_en = EXCLUDED.benefit_summary_en,
			benefit_summary_hi = EXCLUDED.benefit_summary_hi,
			required_docs = EXCLUDED.required_docs,
			form_schema = EXCLUDED.form_schema,
			eligibility_rules = EXCLUDED.eligibility_rules,
			source_url = EXCLUDED.source_url,
			is_active = EXCLUDED.is_active,
			updated_at = NOW()
		RETURNING id
	`, scheme.Slug, scheme.NameEn, scheme.NameHi, scheme.Ministry, scheme.Level,
		scheme.StateCode, scheme.Category, scheme.BenefitSummaryEn, scheme.BenefitSummaryHi,
		reqDocsJSON, formSchemaJSON, rulesJSON, scheme.SourceURL, scheme.IsActive,
	).Scan(&schemeID)
	if err != nil {
		return fmt.Errorf("upsert scheme %q: %w", scheme.Slug, err)
	}
	scheme.ID = schemeID

	if _, err := tx.Exec(ctx, `DELETE FROM scheme_chunks WHERE scheme_id = $1`, schemeID); err != nil {
		return fmt.Errorf("clear old chunks: %w", err)
	}

	for _, ch := range chunks {
		metaJSON, _ := json.Marshal(ch.Metadata)
		_, err := tx.Exec(ctx, `
			INSERT INTO scheme_chunks (scheme_id, chunk_index, section_title, content, metadata, embedding)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, schemeID, ch.ChunkIndex, ch.SectionTitle, ch.Content, metaJSON, pgvector.NewVector(ch.Embedding))
		if err != nil {
			return fmt.Errorf("insert chunk %d: %w", ch.ChunkIndex, err)
		}
	}

	return tx.Commit(ctx)
}

func (p *PostgresStore) ListSchemes(ctx context.Context, stateCode, category, query string) ([]models.Scheme, error) {
	st := strings.ToUpper(strings.TrimSpace(stateCode))
	cat := strings.ToLower(strings.TrimSpace(category))
	q := "%" + strings.ToLower(strings.TrimSpace(query)) + "%"

	rows, err := p.pool.Query(ctx, `
		SELECT id, slug, name_en, name_hi, ministry, level, state_code, category,
		       benefit_summary_en, benefit_summary_hi, required_docs, form_schema,
		       eligibility_rules, COALESCE(source_url, ''), is_active, created_at, updated_at
		FROM schemes
		WHERE is_active = TRUE
		  AND ($1 = '' OR $1 = 'ALL' OR state_code IN ('ALL', $1))
		  AND ($2 = '' OR category = $2)
		  AND ($3 = '%%' OR LOWER(slug || ' ' || name_en || ' ' || name_hi || ' ' || benefit_summary_en) LIKE $3)
		ORDER BY slug ASC
	`, st, cat, q)
	if err != nil {
		return nil, fmt.Errorf("list schemes: %w", err)
	}
	defer rows.Close()

	var out []models.Scheme
	for rows.Next() {
		sc, err := scanScheme(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

func (p *PostgresStore) GetSchemeBySlug(ctx context.Context, slug string) (*models.Scheme, error) {
	row := p.pool.QueryRow(ctx, `
		SELECT id, slug, name_en, name_hi, ministry, level, state_code, category,
		       benefit_summary_en, benefit_summary_hi, required_docs, form_schema,
		       eligibility_rules, COALESCE(source_url, ''), is_active, created_at, updated_at
		FROM schemes WHERE slug = $1
	`, slug)
	sc, err := scanScheme(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &sc, nil
}

func (p *PostgresStore) SearchSchemeChunks(ctx context.Context, queryText string, queryVec []float32, stateCode, schemeSlug string, limit int) ([]models.SchemeChunk, error) {
	if limit <= 0 {
		limit = 8
	}
	st := strings.ToUpper(strings.TrimSpace(stateCode))
	orTSQuery := buildPostgresORTSQuery(queryText)
	poolLimit := limit * 4
	if poolLimit < 24 {
		poolLimit = 24
	}

	// Uses indexed to_tsvector('english', sc.content) matching idx_scheme_chunks_fts GIN index
	// paired with pgvector HNSW cosine similarity and soft state-code affinity boost.
	rows, err := p.pool.Query(ctx, `
		SELECT sc.id, sc.scheme_id, s.slug, s.name_en, s.name_hi,
		       sc.chunk_index, sc.section_title, sc.content, sc.metadata,
		       LEAST(1.0,
		         (0.68 * (1 - (sc.embedding <=> $1))) +
		         (0.28 * CASE WHEN $5 = '' THEN 0.0 ELSE LEAST(1.0, ts_rank_cd(to_tsvector('english', sc.content), to_tsquery('english', $5))) END) +
		         (CASE WHEN $2 <> '' AND $2 <> 'ALL' AND s.state_code = $2 THEN 0.04 ELSE 0.0 END)
		       ) AS similarity
		FROM scheme_chunks sc
		JOIN schemes s ON s.id = sc.scheme_id
		WHERE s.is_active = TRUE
		  AND ($2 = '' OR $2 = 'ALL' OR s.state_code IN ('ALL', $2))
		  AND ($3 = '' OR s.slug = $3)
		ORDER BY similarity DESC
		LIMIT $4
	`, pgvector.NewVector(queryVec), st, schemeSlug, poolLimit, orTSQuery)
	if err != nil {
		return nil, fmt.Errorf("search scheme chunks: %w", err)
	}
	defer rows.Close()

	var candidates []models.SchemeChunk
	for rows.Next() {
		var ch models.SchemeChunk
		var metaBytes []byte
		if err := rows.Scan(&ch.ID, &ch.SchemeID, &ch.SchemeSlug, &ch.SchemeNameEn, &ch.SchemeNameHi,
			&ch.ChunkIndex, &ch.SectionTitle, &ch.Content, &metaBytes, &ch.Similarity); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(metaBytes, &ch.Metadata)
		candidates = append(candidates, ch)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if schemeSlug != "" || len(candidates) <= limit {
		if len(candidates) > limit {
			candidates = candidates[:limit]
		}
		return candidates, nil
	}

	// Mirror MemoryStore per-scheme diversity cap so one scheme never floods top-K slots.
	maxPerScheme := 2
	if limit < 4 {
		maxPerScheme = 1
	}
	counts := make(map[string]int, limit)
	var out, overflow []models.SchemeChunk
	for _, ch := range candidates {
		if counts[ch.SchemeSlug] < maxPerScheme {
			counts[ch.SchemeSlug]++
			out = append(out, ch)
			if len(out) >= limit {
				break
			}
		} else {
			overflow = append(overflow, ch)
		}
	}
	for i := 0; len(out) < limit && i < len(overflow); i++ {
		out = append(out, overflow[i])
	}
	return out, nil
}

// buildPostgresORTSQuery turns expanded search terms into a safe OR-joined to_tsquery string
// so synonym expansions don't collapse results via plainto_tsquery's strict AND semantics.
func buildPostgresORTSQuery(raw string) string {
	toks := uniqueMeaningfulTokens(raw)
	var clean []string
	for _, t := range toks {
		var b strings.Builder
		for _, r := range t {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				b.WriteRune(r)
			}
		}
		if b.Len() >= 2 {
			clean = append(clean, b.String())
			if len(clean) >= 16 {
				break
			}
		}
	}
	return strings.Join(clean, " | ")
}

func (p *PostgresStore) CreateCitizen(ctx context.Context, claims models.UserClaims, c *models.Citizen) error {
	if claims.Role != "admin" {
		if claims.UserID == "" || (c.ManagedByUserID != "" && c.ManagedByUserID != claims.UserID) {
			return ErrForbidden
		}
		c.ManagedByUserID = claims.UserID
	} else if c.ManagedByUserID == "" {
		c.ManagedByUserID = claims.UserID
	}
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	profileJSON, _ := json.Marshal(c.ProfileData)
	provJSON, _ := json.Marshal(c.ProfileProvenance)
	return p.pool.QueryRow(ctx, `
		INSERT INTO citizens (
			id, managed_by_user_id, full_name, phone, state_code, district,
			preferred_lang, profile_data, profile_provenance, consent_given, consent_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING created_at, updated_at
	`, c.ID, c.ManagedByUserID, c.FullName, c.Phone, c.StateCode, c.District,
		c.PreferredLang, profileJSON, provJSON, c.ConsentGiven, c.ConsentAt,
	).Scan(&c.CreatedAt, &c.UpdatedAt)
}

func (p *PostgresStore) ListCitizens(ctx context.Context, claims models.UserClaims) ([]models.CitizenSummary, error) {
	query := `
		SELECT id, managed_by_user_id, full_name, COALESCE(phone, ''), state_code, COALESCE(district, ''),
		       preferred_lang, profile_data, profile_provenance, consent_given, consent_at, created_at, updated_at
		FROM citizens
	`
	var rows pgx.Rows
	var err error
	if claims.Role == "admin" {
		rows, err = p.pool.Query(ctx, query+" ORDER BY created_at DESC")
	} else {
		rows, err = p.pool.Query(ctx, query+" WHERE managed_by_user_id = $1 ORDER BY created_at DESC", claims.UserID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var citizens []models.Citizen
	for rows.Next() {
		c, err := scanCitizen(rows)
		if err != nil {
			return nil, err
		}
		citizens = append(citizens, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]models.CitizenSummary, 0, len(citizens))
	for _, c := range citizens {
		docs, err := p.listDocsRaw(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, summarizeCitizen(c, docs))
	}
	return out, nil
}

func (p *PostgresStore) GetCitizen(ctx context.Context, claims models.UserClaims, citizenID string) (*models.CitizenSummary, error) {
	row := p.pool.QueryRow(ctx, `
		SELECT id, managed_by_user_id, full_name, COALESCE(phone, ''), state_code, COALESCE(district, ''),
		       preferred_lang, profile_data, profile_provenance, consent_given, consent_at, created_at, updated_at
		FROM citizens WHERE id = $1
	`, citizenID)
	c, err := scanCitizen(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if claims.Role != "admin" && c.ManagedByUserID != claims.UserID {
		return nil, ErrForbidden
	}
	docs, err := p.listDocsRaw(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	s := summarizeCitizen(c, docs)
	return &s, nil
}

func (p *PostgresStore) GetCitizenByPhone(ctx context.Context, phone string) (*models.CitizenSummary, error) {
	ph := strings.TrimSpace(phone)
	if ph == "" {
		return nil, ErrNotFound
	}
	row := p.pool.QueryRow(ctx, `
		SELECT id, managed_by_user_id, full_name, COALESCE(phone, ''), state_code, COALESCE(district, ''),
		       preferred_lang, profile_data, profile_provenance, consent_given, consent_at, created_at, updated_at
		FROM citizens WHERE phone = $1 ORDER BY created_at ASC LIMIT 1
	`, ph)
	c, err := scanCitizen(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	docs, err := p.listDocsRaw(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	s := summarizeCitizen(c, docs)
	return &s, nil
}

func (p *PostgresStore) UpdateCitizen(ctx context.Context, claims models.UserClaims, c *models.Citizen) error {
	if _, err := p.GetCitizen(ctx, claims, c.ID); err != nil {
		return err
	}
	profileJSON, _ := json.Marshal(c.ProfileData)
	provJSON, _ := json.Marshal(c.ProfileProvenance)
	err := p.pool.QueryRow(ctx, `
		UPDATE citizens
		SET full_name=$2, phone=$3, state_code=$4, district=$5, preferred_lang=$6,
		    profile_data=$7, profile_provenance=$8, consent_given=$9, consent_at=$10, updated_at=NOW()
		WHERE id=$1 AND ($11 = 'admin' OR managed_by_user_id = $12)
		RETURNING updated_at
	`, c.ID, c.FullName, c.Phone, c.StateCode, c.District, c.PreferredLang,
		profileJSON, provJSON, c.ConsentGiven, c.ConsentAt, claims.Role, claims.UserID).Scan(&c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrForbidden
	}
	return err
}

func (p *PostgresStore) DeleteCitizen(ctx context.Context, claims models.UserClaims, citizenID string) error {
	if _, err := p.GetCitizen(ctx, claims, citizenID); err != nil {
		return err
	}
	tag, err := p.pool.Exec(ctx, `
		DELETE FROM citizens
		WHERE id = $1 AND ($2 = 'admin' OR managed_by_user_id = $3)
	`, citizenID, claims.Role, claims.UserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrForbidden
	}
	return nil
}

func (p *PostgresStore) CreateDocument(ctx context.Context, claims models.UserClaims, doc *models.CitizenDocument) error {
	if _, err := p.GetCitizen(ctx, claims, doc.CitizenID); err != nil {
		return err
	}
	if doc.ID == "" {
		doc.ID = uuid.NewString()
	}
	extJSON, _ := json.Marshal(doc.ExtractedData)
	confJSON, _ := json.Marshal(doc.FieldConfidences)
	warnJSON, _ := json.Marshal(doc.ValidationWarnings)
	err := p.pool.QueryRow(ctx, `
		INSERT INTO citizen_documents (
			id, citizen_id, doc_type, original_filename, mime_type, storage_path,
			ocr_status, image_quality, extracted_data, field_confidences,
			validation_warnings, is_verified_by_user, issued_at, expires_at
		)
		SELECT $1, c.id, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, NULLIF($13,'')::date, NULLIF($14,'')::date
		FROM citizens c
		WHERE c.id = $2 AND ($15 = 'admin' OR c.managed_by_user_id = $16)
		RETURNING created_at, updated_at
	`, doc.ID, doc.CitizenID, doc.DocType, doc.OriginalFilename, doc.MimeType, doc.StoragePath,
		doc.OCRStatus, doc.ImageQuality, extJSON, confJSON, warnJSON, doc.IsVerifiedByUser,
		doc.IssuedAt, doc.ExpiresAt, claims.Role, claims.UserID,
	).Scan(&doc.CreatedAt, &doc.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrForbidden
	}
	return err
}

func (p *PostgresStore) ListDocumentsByCitizen(ctx context.Context, claims models.UserClaims, citizenID string) ([]models.CitizenDocument, error) {
	if _, err := p.GetCitizen(ctx, claims, citizenID); err != nil {
		return nil, err
	}
	return p.listDocsRaw(ctx, citizenID)
}

func (p *PostgresStore) listDocsRaw(ctx context.Context, citizenID string) ([]models.CitizenDocument, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT id, citizen_id, doc_type, original_filename, mime_type, storage_path,
		       ocr_status, image_quality, extracted_data, field_confidences,
		       validation_warnings, is_verified_by_user,
		       COALESCE(to_char(issued_at, 'YYYY-MM-DD'), ''),
		       COALESCE(to_char(expires_at, 'YYYY-MM-DD'), ''),
		       created_at, updated_at
		FROM citizen_documents WHERE citizen_id = $1 ORDER BY created_at ASC
	`, citizenID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.CitizenDocument
	for rows.Next() {
		d, err := scanDocument(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (p *PostgresStore) GetDocument(ctx context.Context, claims models.UserClaims, docID string) (*models.CitizenDocument, error) {
	row := p.pool.QueryRow(ctx, `
		SELECT id, citizen_id, doc_type, original_filename, mime_type, storage_path,
		       ocr_status, image_quality, extracted_data, field_confidences,
		       validation_warnings, is_verified_by_user,
		       COALESCE(to_char(issued_at, 'YYYY-MM-DD'), ''),
		       COALESCE(to_char(expires_at, 'YYYY-MM-DD'), ''),
		       created_at, updated_at
		FROM citizen_documents WHERE id = $1
	`, docID)
	d, err := scanDocument(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if _, err := p.GetCitizen(ctx, claims, d.CitizenID); err != nil {
		return nil, err
	}
	return &d, nil
}

func (p *PostgresStore) UpdateDocument(ctx context.Context, claims models.UserClaims, doc *models.CitizenDocument) error {
	extJSON, _ := json.Marshal(doc.ExtractedData)
	confJSON, _ := json.Marshal(doc.FieldConfidences)
	warnJSON, _ := json.Marshal(doc.ValidationWarnings)
	err := p.pool.QueryRow(ctx, `
		UPDATE citizen_documents d
		SET doc_type=$2, ocr_status=$3, image_quality=$4, extracted_data=$5,
		    field_confidences=$6, validation_warnings=$7, is_verified_by_user=$8, updated_at=NOW()
		FROM citizens c
		WHERE d.id=$1 AND d.citizen_id = c.id
		  AND ($9 = 'admin' OR c.managed_by_user_id = $10)
		RETURNING d.updated_at
	`, doc.ID, doc.DocType, doc.OCRStatus, doc.ImageQuality, extJSON, confJSON, warnJSON, doc.IsVerifiedByUser, claims.Role, claims.UserID).Scan(&doc.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p.resolveScopedWriteErr(ctx, "citizen_documents", doc.ID)
	}
	return err
}

func (p *PostgresStore) DeleteDocument(ctx context.Context, claims models.UserClaims, docID string) error {
	if _, err := p.GetDocument(ctx, claims, docID); err != nil {
		return err
	}
	tag, err := p.pool.Exec(ctx, `
		DELETE FROM citizen_documents d
		USING citizens c
		WHERE d.id = $1 AND d.citizen_id = c.id
		  AND ($2 = 'admin' OR c.managed_by_user_id = $3)
	`, docID, claims.Role, claims.UserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return p.resolveScopedWriteErr(ctx, "citizen_documents", docID)
	}
	return nil
}

func (p *PostgresStore) CreateConversation(ctx context.Context, claims models.UserClaims, conv *models.Conversation) error {
	if _, err := p.GetCitizen(ctx, claims, conv.CitizenID); err != nil {
		return err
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
	ansJSON, _ := json.Marshal(conv.CollectedAnswers)
	err := p.pool.QueryRow(ctx, `
		INSERT INTO conversations (id, citizen_id, initiated_by_user_id, active_scheme_slug, collected_answers, status)
		SELECT $1, c.id, $3, $4, $5, $6
		FROM citizens c
		WHERE c.id = $2 AND ($7 = 'admin' OR c.managed_by_user_id = $8)
		RETURNING created_at, updated_at
	`, conv.ID, conv.CitizenID, conv.InitiatedByUserID, conv.ActiveSchemeSlug, ansJSON, conv.Status, claims.Role, claims.UserID).Scan(&conv.CreatedAt, &conv.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrForbidden
	}
	return err
}

func (p *PostgresStore) GetConversation(ctx context.Context, claims models.UserClaims, convID string) (*models.Conversation, error) {
	var conv models.Conversation
	var ansBytes []byte
	err := p.pool.QueryRow(ctx, `
		SELECT id, citizen_id, initiated_by_user_id, COALESCE(active_scheme_slug, ''),
		       collected_answers, status, created_at, updated_at
		FROM conversations WHERE id = $1
	`, convID).Scan(&conv.ID, &conv.CitizenID, &conv.InitiatedByUserID, &conv.ActiveSchemeSlug,
		&ansBytes, &conv.Status, &conv.CreatedAt, &conv.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if _, err := p.GetCitizen(ctx, claims, conv.CitizenID); err != nil {
		return nil, err
	}
	_ = json.Unmarshal(ansBytes, &conv.CollectedAnswers)
	return &conv, nil
}

func (p *PostgresStore) UpdateConversation(ctx context.Context, claims models.UserClaims, conv *models.Conversation) error {
	ansJSON, _ := json.Marshal(conv.CollectedAnswers)
	err := p.pool.QueryRow(ctx, `
		UPDATE conversations cv
		SET active_scheme_slug=$2, collected_answers=$3, status=$4, updated_at=NOW()
		FROM citizens c
		WHERE cv.id=$1 AND cv.citizen_id = c.id
		  AND ($5 = 'admin' OR c.managed_by_user_id = $6)
		RETURNING cv.updated_at
	`, conv.ID, conv.ActiveSchemeSlug, ansJSON, conv.Status, claims.Role, claims.UserID).Scan(&conv.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p.resolveScopedWriteErr(ctx, "conversations", conv.ID)
	}
	return err
}

func (p *PostgresStore) AppendTurn(ctx context.Context, claims models.UserClaims, turn *models.ConversationTurn) error {
	if turn.ID == "" {
		turn.ID = uuid.NewString()
	}
	outJSON, _ := json.Marshal(turn.StructuredOutput)
	err := p.pool.QueryRow(ctx, `
		INSERT INTO conversation_turns (id, conversation_id, role, transcript, language, structured_output, retrieved_chunk_ids)
		SELECT $1, cv.id, $3, $4, $5, $6, $7
		FROM conversations cv
		JOIN citizens c ON c.id = cv.citizen_id
		WHERE cv.id = $2 AND ($8 = 'admin' OR c.managed_by_user_id = $9)
		RETURNING created_at
	`, turn.ID, turn.ConversationID, turn.Role, turn.Transcript, turn.Language, outJSON, turn.RetrievedChunkIDs, claims.Role, claims.UserID).Scan(&turn.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p.resolveScopedWriteErr(ctx, "conversations", turn.ConversationID)
	}
	return err
}

func (p *PostgresStore) ListTurns(ctx context.Context, claims models.UserClaims, convID string, limit int) ([]models.ConversationTurn, error) {
	if _, err := p.GetConversation(ctx, claims, convID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 20
	}
	rows, err := p.pool.Query(ctx, `
		SELECT t.id, t.conversation_id, t.role, t.transcript, t.language, t.structured_output, t.retrieved_chunk_ids, t.created_at
		FROM conversation_turns t
		JOIN conversations cv ON cv.id = t.conversation_id
		JOIN citizens c ON c.id = cv.citizen_id
		WHERE t.conversation_id = $1 AND ($2 = 'admin' OR c.managed_by_user_id = $3)
		ORDER BY t.created_at DESC LIMIT $4
	`, convID, claims.Role, claims.UserID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.ConversationTurn
	for rows.Next() {
		var t models.ConversationTurn
		var outBytes []byte
		if err := rows.Scan(&t.ID, &t.ConversationID, &t.Role, &t.Transcript, &t.Language, &outBytes, &t.RetrievedChunkIDs, &t.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(outBytes, &t.StructuredOutput)
		out = append(out, t)
	}
	// Reverse to chronological order.
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

func (p *PostgresStore) CreateApplication(ctx context.Context, claims models.UserClaims, app *models.Application) error {
	if _, err := p.GetCitizen(ctx, claims, app.CitizenID); err != nil {
		return err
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
	formJSON, _ := json.Marshal(app.FormData)
	provJSON, _ := json.Marshal(app.FieldProvenance)
	missJSON, _ := json.Marshal(app.MissingRequiredFields)
	riskJSON, _ := json.Marshal(app.RejectionRisks)
	if app.PortalState == "" {
		if app.Status == "ready" {
			app.PortalState = "READY_TO_APPLY"
		} else {
			app.PortalState = "DRAFT"
		}
	}
	evMap := app.SubmissionEvidence
	if evMap == nil {
		evMap = map[string]any{}
	}
	evJSON, _ := json.Marshal(evMap)
	var convID *string
	if app.ConversationID != "" {
		convID = &app.ConversationID
	}
	err := p.pool.QueryRow(ctx, `
		INSERT INTO applications (
			id, citizen_id, scheme_id, conversation_id, created_by_user_id,
			form_data, field_provenance, missing_required_fields, rejection_risks,
			risk_level, status, submission_mode, disclaimer, tracking_ref,
			portal_state, external_ref, portal_name, submission_evidence,
			status_verification_source, portal_submitted_at, portal_last_error, submitted_at
		)
		SELECT $1, c.id, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14,
		       $15, $16, $17, $18, $19, $20, $21, $22
		FROM citizens c
		WHERE c.id = $2 AND ($23 = 'admin' OR c.managed_by_user_id = $24)
		RETURNING created_at, updated_at
	`, app.ID, app.CitizenID, app.SchemeID, convID, app.CreatedByUserID,
		formJSON, provJSON, missJSON, riskJSON, app.RiskLevel, app.Status, app.SubmissionMode, app.Disclaimer, app.TrackingRef,
		app.PortalState, app.ExternalRef, app.PortalName, evJSON, app.StatusVerificationSource, app.PortalSubmittedAt, app.PortalLastError, app.SubmittedAt, claims.Role, claims.UserID,
	).Scan(&app.CreatedAt, &app.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrForbidden
	}
	return err
}

func (p *PostgresStore) ListApplications(ctx context.Context, claims models.UserClaims, citizenID, status string) ([]models.Application, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT a.id, a.citizen_id, a.scheme_id, s.slug, s.name_en, s.name_hi,
		       COALESCE(a.conversation_id::text, ''), a.created_by_user_id,
		       a.form_data, a.field_provenance, a.missing_required_fields, a.rejection_risks,
		       a.risk_level, a.status, COALESCE(a.submission_mode, ''), COALESCE(a.disclaimer, ''),
		       COALESCE(a.tracking_ref, ''), COALESCE(a.portal_state, 'DRAFT'), COALESCE(a.external_ref, ''),
		       COALESCE(a.portal_name, ''), COALESCE(a.submission_evidence, '{}'::jsonb),
		       COALESCE(a.status_verification_source, ''), a.portal_submitted_at, COALESCE(a.portal_last_error, ''),
		       a.submitted_at, a.created_at, a.updated_at
		FROM applications a
		JOIN schemes s ON s.id = a.scheme_id
		JOIN citizens c ON c.id = a.citizen_id
		WHERE ($1 = 'admin' OR c.managed_by_user_id = $2)
		  AND ($3 = '' OR a.citizen_id::text = $3)
		  AND ($4 = '' OR a.status = $4)
		ORDER BY a.updated_at DESC
	`, claims.Role, claims.UserID, citizenID, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Application
	for rows.Next() {
		a, err := scanApplication(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (p *PostgresStore) GetApplication(ctx context.Context, claims models.UserClaims, appID string) (*models.Application, error) {
	row := p.pool.QueryRow(ctx, `
		SELECT a.id, a.citizen_id, a.scheme_id, s.slug, s.name_en, s.name_hi,
		       COALESCE(a.conversation_id::text, ''), a.created_by_user_id,
		       a.form_data, a.field_provenance, a.missing_required_fields, a.rejection_risks,
		       a.risk_level, a.status, COALESCE(a.submission_mode, ''), COALESCE(a.disclaimer, ''),
		       COALESCE(a.tracking_ref, ''), COALESCE(a.portal_state, 'DRAFT'), COALESCE(a.external_ref, ''),
		       COALESCE(a.portal_name, ''), COALESCE(a.submission_evidence, '{}'::jsonb),
		       COALESCE(a.status_verification_source, ''), a.portal_submitted_at, COALESCE(a.portal_last_error, ''),
		       a.submitted_at, a.created_at, a.updated_at
		FROM applications a
		JOIN schemes s ON s.id = a.scheme_id
		WHERE a.id = $1
	`, appID)
	a, err := scanApplication(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if _, err := p.GetCitizen(ctx, claims, a.CitizenID); err != nil {
		return nil, err
	}
	return &a, nil
}

func (p *PostgresStore) UpdateApplication(ctx context.Context, claims models.UserClaims, app *models.Application) error {
	formJSON, _ := json.Marshal(app.FormData)
	provJSON, _ := json.Marshal(app.FieldProvenance)
	missJSON, _ := json.Marshal(app.MissingRequiredFields)
	riskJSON, _ := json.Marshal(app.RejectionRisks)
	evMap := app.SubmissionEvidence
	if evMap == nil {
		evMap = map[string]any{}
	}
	evJSON, _ := json.Marshal(evMap)
	if app.PortalState == "" {
		if app.Status == "ready" {
			app.PortalState = "READY_TO_APPLY"
		} else {
			app.PortalState = "DRAFT"
		}
	}
	err := p.pool.QueryRow(ctx, `
		UPDATE applications a
		SET form_data=$2, field_provenance=$3, missing_required_fields=$4,
		    rejection_risks=$5, risk_level=$6, status=$7, submission_mode=$8, disclaimer=$9,
		    tracking_ref=$10, portal_state=$11, external_ref=$12, portal_name=$13,
		    submission_evidence=$14, status_verification_source=$15, portal_submitted_at=$16,
		    portal_last_error=$17, submitted_at=$18, updated_at=NOW()
		FROM citizens c
		WHERE a.id=$1 AND a.citizen_id = c.id
		  AND ($19 = 'admin' OR c.managed_by_user_id = $20)
		RETURNING a.updated_at
	`, app.ID, formJSON, provJSON, missJSON, riskJSON, app.RiskLevel, app.Status, app.SubmissionMode, app.Disclaimer,
		app.TrackingRef, app.PortalState, app.ExternalRef, app.PortalName, evJSON, app.StatusVerificationSource,
		app.PortalSubmittedAt, app.PortalLastError, app.SubmittedAt, claims.Role, claims.UserID).Scan(&app.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p.resolveScopedWriteErr(ctx, "applications", app.ID)
	}
	return err
}

func (p *PostgresStore) resolveScopedWriteErr(ctx context.Context, table, id string) error {
	allowedTables := map[string]bool{
		"citizen_documents": true,
		"conversations":     true,
		"applications":      true,
	}
	if !allowedTables[table] {
		return ErrForbidden
	}
	var exists bool
	err := p.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+table+` WHERE id = $1)`, id).Scan(&exists)
	if err != nil {
		return err
	}
	if exists {
		return ErrForbidden
	}
	return ErrNotFound
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanScheme(r rowScanner) (models.Scheme, error) {
	var sc models.Scheme
	var reqB, formB, ruleB []byte
	err := r.Scan(&sc.ID, &sc.Slug, &sc.NameEn, &sc.NameHi, &sc.Ministry, &sc.Level,
		&sc.StateCode, &sc.Category, &sc.BenefitSummaryEn, &sc.BenefitSummaryHi,
		&reqB, &formB, &ruleB, &sc.SourceURL, &sc.IsActive, &sc.CreatedAt, &sc.UpdatedAt)
	if err != nil {
		return sc, err
	}
	_ = json.Unmarshal(reqB, &sc.RequiredDocs)
	_ = json.Unmarshal(formB, &sc.FormSchema)
	_ = json.Unmarshal(ruleB, &sc.EligibilityRules)
	return sc, nil
}

func scanCitizen(r rowScanner) (models.Citizen, error) {
	var c models.Citizen
	var profB, provB []byte
	err := r.Scan(&c.ID, &c.ManagedByUserID, &c.FullName, &c.Phone, &c.StateCode, &c.District,
		&c.PreferredLang, &profB, &provB, &c.ConsentGiven, &c.ConsentAt, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return c, err
	}
	_ = json.Unmarshal(profB, &c.ProfileData)
	_ = json.Unmarshal(provB, &c.ProfileProvenance)
	return c, nil
}

func scanDocument(r rowScanner) (models.CitizenDocument, error) {
	var d models.CitizenDocument
	var extB, confB, warnB []byte
	err := r.Scan(&d.ID, &d.CitizenID, &d.DocType, &d.OriginalFilename, &d.MimeType, &d.StoragePath,
		&d.OCRStatus, &d.ImageQuality, &extB, &confB, &warnB, &d.IsVerifiedByUser,
		&d.IssuedAt, &d.ExpiresAt, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return d, err
	}
	_ = json.Unmarshal(extB, &d.ExtractedData)
	_ = json.Unmarshal(confB, &d.FieldConfidences)
	_ = json.Unmarshal(warnB, &d.ValidationWarnings)
	return d, nil
}

func scanApplication(r rowScanner) (models.Application, error) {
	var a models.Application
	var formB, provB, missB, riskB, evB []byte
	err := r.Scan(&a.ID, &a.CitizenID, &a.SchemeID, &a.SchemeSlug, &a.SchemeNameEn, &a.SchemeNameHi,
		&a.ConversationID, &a.CreatedByUserID, &formB, &provB, &missB, &riskB,
		&a.RiskLevel, &a.Status, &a.SubmissionMode, &a.Disclaimer, &a.TrackingRef,
		&a.PortalState, &a.ExternalRef, &a.PortalName, &evB, &a.StatusVerificationSource,
		&a.PortalSubmittedAt, &a.PortalLastError, &a.SubmittedAt, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return a, err
	}
	_ = json.Unmarshal(formB, &a.FormData)
	_ = json.Unmarshal(provB, &a.FieldProvenance)
	_ = json.Unmarshal(missB, &a.MissingRequiredFields)
	_ = json.Unmarshal(riskB, &a.RejectionRisks)
	if len(evB) > 0 {
		_ = json.Unmarshal(evB, &a.SubmissionEvidence)
	}
	return a, nil
}

func summarizeCitizen(c models.Citizen, docs []models.CitizenDocument) models.CitizenSummary {
	docSet := make(map[string]bool)
	verified := 0
	for _, d := range docs {
		docSet[d.DocType] = true
		if d.IsVerifiedByUser {
			verified++
		}
	}
	var docTypes []string
	for k := range docSet {
		docTypes = append(docTypes, k)
	}
	sort.Strings(docTypes)
	warnings := ocr.VerifyVaultConsistency(docs, time.Now().UTC())
	return models.CitizenSummary{
		Citizen:             c,
		DocumentCount:       len(docs),
		VerifiedDocCount:    verified,
		UploadedDocTypes:    docTypes,
		ValidationWarnings:  warnings,
		HighestRiskSeverity: ocr.HighestSeverity(warnings),
	}
}
