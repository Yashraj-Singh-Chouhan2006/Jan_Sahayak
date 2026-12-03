-- ============================================================================
-- JanSahayak Initial Schema (PostgreSQL + pgvector on Supabase)
-- Run in Supabase SQL Editor or via Supabase CLI migrations
-- ============================================================================

CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS vector;

-- 1. User Profiles (extends Supabase auth.users)
CREATE TABLE IF NOT EXISTS users_profile (
    id UUID PRIMARY KEY REFERENCES auth.users(id) ON DELETE CASCADE,
    role TEXT NOT NULL DEFAULT 'citizen' CHECK (role IN ('citizen', 'csc_operator', 'admin')),
    full_name TEXT NOT NULL DEFAULT '',
    csc_center_id TEXT,
    preferred_lang TEXT NOT NULL DEFAULT 'hi-IN',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. Citizens (Beneficiary entities; a citizen owns 1 row, a CSC operator manages many)
CREATE TABLE IF NOT EXISTS citizens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    managed_by_user_id UUID NOT NULL,
    full_name TEXT NOT NULL,
    phone TEXT,
    state_code TEXT NOT NULL DEFAULT 'ALL',
    district TEXT,
    preferred_lang TEXT NOT NULL DEFAULT 'hi-IN',
    profile_data JSONB NOT NULL DEFAULT '{}'::jsonb,
    profile_provenance JSONB NOT NULL DEFAULT '{}'::jsonb,
    consent_given BOOLEAN NOT NULL DEFAULT FALSE,
    consent_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_citizens_managed_by ON citizens (managed_by_user_id);

-- 3. Citizen Documents (Persistent Document Vault)
CREATE TABLE IF NOT EXISTS citizen_documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    citizen_id UUID NOT NULL REFERENCES citizens(id) ON DELETE CASCADE,
    doc_type TEXT NOT NULL CHECK (doc_type IN (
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
    )),
    original_filename TEXT NOT NULL DEFAULT '',
    mime_type TEXT NOT NULL DEFAULT '',
    storage_path TEXT NOT NULL,
    ocr_status TEXT NOT NULL DEFAULT 'pending' CHECK (ocr_status IN ('pending', 'processing', 'completed', 'failed')),
    image_quality TEXT NOT NULL DEFAULT 'good' CHECK (image_quality IN ('good', 'blurry', 'partially_cropped', 'unreadable')),
    extracted_data JSONB NOT NULL DEFAULT '{}'::jsonb,
    field_confidences JSONB NOT NULL DEFAULT '{}'::jsonb,
    validation_warnings JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_verified_by_user BOOLEAN NOT NULL DEFAULT FALSE,
    issued_at DATE,
    expires_at DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_citizen_docs_citizen_id ON citizen_documents (citizen_id);
CREATE INDEX IF NOT EXISTS idx_citizen_docs_type ON citizen_documents (citizen_id, doc_type);

-- 4. Government Schemes Catalog
CREATE TABLE IF NOT EXISTS schemes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug TEXT NOT NULL UNIQUE,
    name_en TEXT NOT NULL,
    name_hi TEXT NOT NULL,
    ministry TEXT NOT NULL DEFAULT '',
    level TEXT NOT NULL DEFAULT 'central' CHECK (level IN ('central', 'state')),
    state_code TEXT NOT NULL DEFAULT 'ALL',
    category TEXT NOT NULL DEFAULT 'welfare',
    benefit_summary_en TEXT NOT NULL DEFAULT '',
    benefit_summary_hi TEXT NOT NULL DEFAULT '',
    required_docs JSONB NOT NULL DEFAULT '[]'::jsonb,
    form_schema JSONB NOT NULL DEFAULT '{}'::jsonb,
    eligibility_rules JSONB NOT NULL DEFAULT '{}'::jsonb,
    source_url TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_schemes_state_category ON schemes (state_code, category) WHERE is_active = TRUE;

-- 5. Scheme Knowledge Chunks for RAG (1536-dim Gemini Embedding)
CREATE TABLE IF NOT EXISTS scheme_chunks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    scheme_id UUID NOT NULL REFERENCES schemes(id) ON DELETE CASCADE,
    chunk_index INT NOT NULL,
    section_title TEXT NOT NULL DEFAULT '',
    content TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    embedding vector(1536) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (scheme_id, chunk_index)
);

CREATE INDEX IF NOT EXISTS idx_scheme_chunks_scheme_id ON scheme_chunks (scheme_id);
CREATE INDEX IF NOT EXISTS idx_scheme_chunks_embedding_hnsw
    ON scheme_chunks USING hnsw (embedding vector_cosine_ops);
CREATE INDEX IF NOT EXISTS idx_scheme_chunks_fts
    ON scheme_chunks USING gin (to_tsvector('english', content));

-- 6. Voice / Chat Conversations
CREATE TABLE IF NOT EXISTS conversations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    citizen_id UUID NOT NULL REFERENCES citizens(id) ON DELETE CASCADE,
    initiated_by_user_id UUID NOT NULL,
    active_scheme_slug TEXT,
    collected_answers JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'completed', 'archived')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_conversations_citizen ON conversations (citizen_id);

-- 7. Conversation Turns
CREATE TABLE IF NOT EXISTS conversation_turns (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('user', 'assistant')),
    transcript TEXT NOT NULL,
    language TEXT NOT NULL DEFAULT 'hi-IN',
    structured_output JSONB NOT NULL DEFAULT '{}'::jsonb,
    retrieved_chunk_ids UUID[] NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_turns_conversation ON conversation_turns (conversation_id, created_at);

-- 8. Applications (Auto-Filled Drafts & Submissions)
CREATE TABLE IF NOT EXISTS applications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    citizen_id UUID NOT NULL REFERENCES citizens(id) ON DELETE CASCADE,
    scheme_id UUID NOT NULL REFERENCES schemes(id) ON DELETE RESTRICT,
    conversation_id UUID REFERENCES conversations(id) ON DELETE SET NULL,
    created_by_user_id UUID NOT NULL,
    form_data JSONB NOT NULL DEFAULT '{}'::jsonb,
    field_provenance JSONB NOT NULL DEFAULT '{}'::jsonb,
    missing_required_fields JSONB NOT NULL DEFAULT '[]'::jsonb,
    rejection_risks JSONB NOT NULL DEFAULT '[]'::jsonb,
    risk_level TEXT NOT NULL DEFAULT 'LOW' CHECK (risk_level IN ('LOW', 'MEDIUM', 'HIGH')),
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'ready', 'submitted', 'rejected')),
    tracking_ref TEXT,
    submitted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_applications_citizen_scheme ON applications (citizen_id, scheme_id);
CREATE INDEX IF NOT EXISTS idx_applications_created_by ON applications (created_by_user_id, status);
