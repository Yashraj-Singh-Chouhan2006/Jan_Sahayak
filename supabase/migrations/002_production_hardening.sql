-- ============================================================================
-- JanSahayak Additive Production Hardening Migration (002)
-- Safe for already-migrated Supabase databases; preserves all existing data.
-- ============================================================================

-- 1. Honest local application packet metadata on applications table
ALTER TABLE applications
    ADD COLUMN IF NOT EXISTS submission_mode TEXT NOT NULL DEFAULT '';

ALTER TABLE applications
    ADD COLUMN IF NOT EXISTS disclaimer TEXT NOT NULL DEFAULT '';

-- 2. Track embedding model metadata on RAG chunks & ensure HNSW + GIN indexes
ALTER TABLE scheme_chunks
    ADD COLUMN IF NOT EXISTS embedding_model TEXT NOT NULL DEFAULT 'gemini-embedding-001';

CREATE INDEX IF NOT EXISTS idx_scheme_chunks_embedding_hnsw
    ON scheme_chunks USING hnsw (embedding vector_cosine_ops);

CREATE INDEX IF NOT EXISTS idx_scheme_chunks_fts
    ON scheme_chunks USING gin (to_tsvector('english', content));

-- 3. Indexed phone lookup for OTP sign-in (avoids scanning all tenants)
CREATE INDEX IF NOT EXISTS idx_citizens_phone
    ON citizens (phone) WHERE phone IS NOT NULL AND phone <> '';

-- 4. Support OTP users decoupled from auth.users while preserving valid UUID IDs
ALTER TABLE users_profile
    DROP CONSTRAINT IF EXISTS users_profile_id_fkey;

-- 5. Expanded Indian welfare Document Vault slot catalog (idempotent constraint refresh)
ALTER TABLE citizen_documents
    DROP CONSTRAINT IF EXISTS citizen_documents_doc_type_check;

ALTER TABLE citizen_documents
    ADD CONSTRAINT citizen_documents_doc_type_check CHECK (doc_type IN (
        'aadhaar',
        'pan',
        'bank_passbook',
        'income_certificate',
        'caste_certificate',
        'land_record',
        'ration_card',
        'samagra_id',
        'domicile_certificate',
        'marksheet_10',
        'marksheet_12',
        'birth_certificate',
        'photo',
        'other'
    ));

-- 6. Supabase Row-Level Security (RLS) across all catalog and PII tables
ALTER TABLE users_profile ENABLE ROW LEVEL SECURITY;
ALTER TABLE citizens ENABLE ROW LEVEL SECURITY;
ALTER TABLE citizen_documents ENABLE ROW LEVEL SECURITY;
ALTER TABLE schemes ENABLE ROW LEVEL SECURITY;
ALTER TABLE scheme_chunks ENABLE ROW LEVEL SECURITY;
ALTER TABLE conversations ENABLE ROW LEVEL SECURITY;
ALTER TABLE conversation_turns ENABLE ROW LEVEL SECURITY;
ALTER TABLE applications ENABLE ROW LEVEL SECURITY;

-- Catalog tables: read-only access for active schemes
DROP POLICY IF EXISTS "schemes_read_active" ON schemes;
CREATE POLICY "schemes_read_active" ON schemes
    FOR SELECT USING (is_active = TRUE);

DROP POLICY IF EXISTS "scheme_chunks_read_active" ON scheme_chunks;
CREATE POLICY "scheme_chunks_read_active" ON scheme_chunks
    FOR SELECT USING (
        EXISTS (
            SELECT 1 FROM schemes s
            WHERE s.id = scheme_chunks.scheme_id AND s.is_active = TRUE
        )
    );

-- User profile: owner or admin JWT claim
DROP POLICY IF EXISTS "users_profile_self_or_admin" ON users_profile;
CREATE POLICY "users_profile_self_or_admin" ON users_profile
    FOR ALL USING (
        id = auth.uid()
        OR COALESCE(auth.jwt()->'app_metadata'->>'role', '') = 'admin'
    )
    WITH CHECK (
        id = auth.uid()
        OR COALESCE(auth.jwt()->'app_metadata'->>'role', '') = 'admin'
    );

-- Citizens: managed_by_user_id owner or admin
DROP POLICY IF EXISTS "citizens_owner_or_admin" ON citizens;
CREATE POLICY "citizens_owner_or_admin" ON citizens
    FOR ALL USING (
        managed_by_user_id = auth.uid()
        OR COALESCE(auth.jwt()->'app_metadata'->>'role', '') = 'admin'
    )
    WITH CHECK (
        managed_by_user_id = auth.uid()
        OR COALESCE(auth.jwt()->'app_metadata'->>'role', '') = 'admin'
    );

-- Citizen documents: strictly scoped through parent citizen ownership
DROP POLICY IF EXISTS "citizen_documents_owner_or_admin" ON citizen_documents;
CREATE POLICY "citizen_documents_owner_or_admin" ON citizen_documents
    FOR ALL USING (
        EXISTS (
            SELECT 1 FROM citizens c
            WHERE c.id = citizen_documents.citizen_id
              AND (c.managed_by_user_id = auth.uid() OR COALESCE(auth.jwt()->'app_metadata'->>'role', '') = 'admin')
        )
    )
    WITH CHECK (
        EXISTS (
            SELECT 1 FROM citizens c
            WHERE c.id = citizen_documents.citizen_id
              AND (c.managed_by_user_id = auth.uid() OR COALESCE(auth.jwt()->'app_metadata'->>'role', '') = 'admin')
        )
    );

-- Conversations: scoped through parent citizen ownership
DROP POLICY IF EXISTS "conversations_owner_or_admin" ON conversations;
CREATE POLICY "conversations_owner_or_admin" ON conversations
    FOR ALL USING (
        EXISTS (
            SELECT 1 FROM citizens c
            WHERE c.id = conversations.citizen_id
              AND (c.managed_by_user_id = auth.uid() OR COALESCE(auth.jwt()->'app_metadata'->>'role', '') = 'admin')
        )
    )
    WITH CHECK (
        EXISTS (
            SELECT 1 FROM citizens c
            WHERE c.id = conversations.citizen_id
              AND (c.managed_by_user_id = auth.uid() OR COALESCE(auth.jwt()->'app_metadata'->>'role', '') = 'admin')
        )
    );

-- Conversation turns: scoped via conversation -> citizen ownership
DROP POLICY IF EXISTS "conversation_turns_owner_or_admin" ON conversation_turns;
CREATE POLICY "conversation_turns_owner_or_admin" ON conversation_turns
    FOR ALL USING (
        EXISTS (
            SELECT 1 FROM conversations cv
            JOIN citizens c ON c.id = cv.citizen_id
            WHERE cv.id = conversation_turns.conversation_id
              AND (c.managed_by_user_id = auth.uid() OR COALESCE(auth.jwt()->'app_metadata'->>'role', '') = 'admin')
        )
    )
    WITH CHECK (
        EXISTS (
            SELECT 1 FROM conversations cv
            JOIN citizens c ON c.id = cv.citizen_id
            WHERE cv.id = conversation_turns.conversation_id
              AND (c.managed_by_user_id = auth.uid() OR COALESCE(auth.jwt()->'app_metadata'->>'role', '') = 'admin')
        )
    );

-- Applications: scoped through parent citizen ownership
DROP POLICY IF EXISTS "applications_owner_or_admin" ON applications;
CREATE POLICY "applications_owner_or_admin" ON applications
    FOR ALL USING (
        EXISTS (
            SELECT 1 FROM citizens c
            WHERE c.id = applications.citizen_id
              AND (c.managed_by_user_id = auth.uid() OR COALESCE(auth.jwt()->'app_metadata'->>'role', '') = 'admin')
        )
    )
    WITH CHECK (
        EXISTS (
            SELECT 1 FROM citizens c
            WHERE c.id = applications.citizen_id
              AND (c.managed_by_user_id = auth.uid() OR COALESCE(auth.jwt()->'app_metadata'->>'role', '') = 'admin')
        )
    );
