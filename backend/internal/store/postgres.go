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
	rows, err := p.pool.Query(ctx, `
		SELECT sc.id, sc.scheme_id, s.slug, s.name_en, s.name_hi,
		       sc.chunk_index, sc.section_title, sc.content, sc.metadata,
		       (0.75 * (1 - (sc.embedding <=> $1))) +
		       (0.25 * LEAST(1.0, ts_rank_cd(to_tsvector('english', sc.content), plainto_tsquery('english', $5)))) AS similarity
		FROM scheme_chunks sc
		JOIN schemes s ON s.id = sc.scheme_id
		WHERE s.is_active = TRUE
		  AND ($2 = '' OR $2 = 'ALL' OR s.state_code IN ('ALL', $2))
		  AND ($3 = '' OR s.slug = $3)
		ORDER BY similarity DESC
		LIMIT $4
	`, pgvector.NewVector(queryVec), st, schemeSlug, limit, queryText)
	if err != nil {
		return nil, fmt.Errorf("search scheme chunks: %w", err)
	}
	defer rows.Close()

	var out []models.SchemeChunk
	for rows.Next() {
		var ch models.SchemeChunk
		var metaBytes []byte
		if err := rows.Scan(&ch.ID, &ch.SchemeID, &ch.SchemeSlug, &ch.SchemeNameEn, &ch.SchemeNameHi,
			&ch.ChunkIndex, &ch.SectionTitle, &ch.Content, &metaBytes, &ch.Similarity); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(metaBytes, &ch.Metadata)
		out = append(out, ch)
	}
	return out, rows.Err()
}

func (p *PostgresStore) CreateCitizen(ctx context.Context, c *models.Citizen) error {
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

func (p *PostgresStore) UpdateCitizen(ctx context.Context, claims models.UserClaims, c *models.Citizen) error {
	existing, err := p.GetCitizen(ctx, claims, c.ID)
	if err != nil {
		return err
	}
	_ = existing
	profileJSON, _ := json.Marshal(c.ProfileData)
	provJSON, _ := json.Marshal(c.ProfileProvenance)
	return p.pool.QueryRow(ctx, `
		UPDATE citizens
		SET full_name=$2, phone=$3, state_code=$4, district=$5, preferred_lang=$6,
		    profile_data=$7, profile_provenance=$8, consent_given=$9, consent_at=$10, updated_at=NOW()
		WHERE id=$1
		RETURNING updated_at
	`, c.ID, c.FullName, c.Phone, c.StateCode, c.District, c.PreferredLang,
		profileJSON, provJSON, c.ConsentGiven, c.ConsentAt).Scan(&c.UpdatedAt)
}

func (p *PostgresStore) CreateDocument(ctx context.Context, doc *models.CitizenDocument) error {
	if doc.ID == "" {
		doc.ID = uuid.NewString()
	}
	extJSON, _ := json.Marshal(doc.ExtractedData)
	confJSON, _ := json.Marshal(doc.FieldConfidences)
	warnJSON, _ := json.Marshal(doc.ValidationWarnings)
	return p.pool.QueryRow(ctx, `
		INSERT INTO citizen_documents (
			id, citizen_id, doc_type, original_filename, mime_type, storage_path,
			ocr_status, image_quality, extracted_data, field_confidences,
			validation_warnings, is_verified_by_user, issued_at, expires_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,NULLIF($13,'')::date,NULLIF($14,'')::date)
		RETURNING created_at, updated_at
	`, doc.ID, doc.CitizenID, doc.DocType, doc.OriginalFilename, doc.MimeType, doc.StoragePath,
		doc.OCRStatus, doc.ImageQuality, extJSON, confJSON, warnJSON, doc.IsVerifiedByUser,
		doc.IssuedAt, doc.ExpiresAt,
	).Scan(&doc.CreatedAt, &doc.UpdatedAt)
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

func (p *PostgresStore) UpdateDocument(ctx context.Context, doc *models.CitizenDocument) error {
	extJSON, _ := json.Marshal(doc.ExtractedData)
	confJSON, _ := json.Marshal(doc.FieldConfidences)
	warnJSON, _ := json.Marshal(doc.ValidationWarnings)
	return p.pool.QueryRow(ctx, `
		UPDATE citizen_documents
		SET doc_type=$2, ocr_status=$3, image_quality=$4, extracted_data=$5,
		    field_confidences=$6, validation_warnings=$7, is_verified_by_user=$8, updated_at=NOW()
		WHERE id=$1
		RETURNING updated_at
	`, doc.ID, doc.DocType, doc.OCRStatus, doc.ImageQuality, extJSON, confJSON, warnJSON, doc.IsVerifiedByUser).Scan(&doc.UpdatedAt)
}

func (p *PostgresStore) DeleteDocument(ctx context.Context, claims models.UserClaims, docID string) error {
	if _, err := p.GetDocument(ctx, claims, docID); err != nil {
		return err
	}
	_, err := p.pool.Exec(ctx, `DELETE FROM citizen_documents WHERE id = $1`, docID)
	return err
}

func (p *PostgresStore) CreateConversation(ctx context.Context, conv *models.Conversation) error {
	if conv.ID == "" {
		conv.ID = uuid.NewString()
	}
	ansJSON, _ := json.Marshal(conv.CollectedAnswers)
	return p.pool.QueryRow(ctx, `
		INSERT INTO conversations (id, citizen_id, initiated_by_user_id, active_scheme_slug, collected_answers, status)
		VALUES ($1,$2,$3,$4,$5,$6)
		RETURNING created_at, updated_at
	`, conv.ID, conv.CitizenID, conv.InitiatedByUserID, conv.ActiveSchemeSlug, ansJSON, conv.Status).Scan(&conv.CreatedAt, &conv.UpdatedAt)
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

func (p *PostgresStore) UpdateConversation(ctx context.Context, conv *models.Conversation) error {
	ansJSON, _ := json.Marshal(conv.CollectedAnswers)
	return p.pool.QueryRow(ctx, `
		UPDATE conversations SET active_scheme_slug=$2, collected_answers=$3, status=$4, updated_at=NOW()
		WHERE id=$1 RETURNING updated_at
	`, conv.ID, conv.ActiveSchemeSlug, ansJSON, conv.Status).Scan(&conv.UpdatedAt)
}

func (p *PostgresStore) AppendTurn(ctx context.Context, turn *models.ConversationTurn) error {
	if turn.ID == "" {
		turn.ID = uuid.NewString()
	}
	outJSON, _ := json.Marshal(turn.StructuredOutput)
	return p.pool.QueryRow(ctx, `
		INSERT INTO conversation_turns (id, conversation_id, role, transcript, language, structured_output, retrieved_chunk_ids)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		RETURNING created_at
	`, turn.ID, turn.ConversationID, turn.Role, turn.Transcript, turn.Language, outJSON, turn.RetrievedChunkIDs).Scan(&turn.CreatedAt)
}

func (p *PostgresStore) ListTurns(ctx context.Context, convID string, limit int) ([]models.ConversationTurn, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := p.pool.Query(ctx, `
		SELECT id, conversation_id, role, transcript, language, structured_output, retrieved_chunk_ids, created_at
		FROM conversation_turns WHERE conversation_id = $1
		ORDER BY created_at DESC LIMIT $2
	`, convID, limit)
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

func (p *PostgresStore) CreateApplication(ctx context.Context, app *models.Application) error {
	if app.ID == "" {
		app.ID = uuid.NewString()
	}
	formJSON, _ := json.Marshal(app.FormData)
	provJSON, _ := json.Marshal(app.FieldProvenance)
	missJSON, _ := json.Marshal(app.MissingRequiredFields)
	riskJSON, _ := json.Marshal(app.RejectionRisks)
	var convID *string
	if app.ConversationID != "" {
		convID = &app.ConversationID
	}
	return p.pool.QueryRow(ctx, `
		INSERT INTO applications (
			id, citizen_id, scheme_id, conversation_id, created_by_user_id,
			form_data, field_provenance, missing_required_fields, rejection_risks,
			risk_level, status, tracking_ref, submitted_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		RETURNING created_at, updated_at
	`, app.ID, app.CitizenID, app.SchemeID, convID, app.CreatedByUserID,
		formJSON, provJSON, missJSON, riskJSON, app.RiskLevel, app.Status, app.TrackingRef, app.SubmittedAt,
	).Scan(&app.CreatedAt, &app.UpdatedAt)
}

func (p *PostgresStore) ListApplications(ctx context.Context, claims models.UserClaims, citizenID, status string) ([]models.Application, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT a.id, a.citizen_id, a.scheme_id, s.slug, s.name_en, s.name_hi,
		       COALESCE(a.conversation_id::text, ''), a.created_by_user_id,
		       a.form_data, a.field_provenance, a.missing_required_fields, a.rejection_risks,
		       a.risk_level, a.status, COALESCE(a.tracking_ref, ''), a.submitted_at, a.created_at, a.updated_at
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
		       a.risk_level, a.status, COALESCE(a.tracking_ref, ''), a.submitted_at, a.created_at, a.updated_at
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

func (p *PostgresStore) UpdateApplication(ctx context.Context, app *models.Application) error {
	formJSON, _ := json.Marshal(app.FormData)
	provJSON, _ := json.Marshal(app.FieldProvenance)
	missJSON, _ := json.Marshal(app.MissingRequiredFields)
	riskJSON, _ := json.Marshal(app.RejectionRisks)
	return p.pool.QueryRow(ctx, `
		UPDATE applications
		SET form_data=$2, field_provenance=$3, missing_required_fields=$4,
		    rejection_risks=$5, risk_level=$6, status=$7, tracking_ref=$8,
		    submitted_at=$9, updated_at=NOW()
		WHERE id=$1
		RETURNING updated_at
	`, app.ID, formJSON, provJSON, missJSON, riskJSON, app.RiskLevel, app.Status, app.TrackingRef, app.SubmittedAt).Scan(&app.UpdatedAt)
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
	var formB, provB, missB, riskB []byte
	err := r.Scan(&a.ID, &a.CitizenID, &a.SchemeID, &a.SchemeSlug, &a.SchemeNameEn, &a.SchemeNameHi,
		&a.ConversationID, &a.CreatedByUserID, &formB, &provB, &missB, &riskB,
		&a.RiskLevel, &a.Status, &a.TrackingRef, &a.SubmittedAt, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return a, err
	}
	_ = json.Unmarshal(formB, &a.FormData)
	_ = json.Unmarshal(provB, &a.FieldProvenance)
	_ = json.Unmarshal(missB, &a.MissingRequiredFields)
	_ = json.Unmarshal(riskB, &a.RejectionRisks)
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
