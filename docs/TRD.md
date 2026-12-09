# Technical Requirements Document (TRD): JanSahayak

- **Project**: JanSahayak — Vernacular Voice-to-Form Welfare & Service Copilot
- **Version**: 2.0 (Updated with Flutter UI, Groq LLM, Multi-Topic Memory, Native TTS, and Live Browser Streaming)
- **Backend Stack**: Go `1.27+`, `go-chi/chi/v5`, `jackc/pgx/v5`, `pgvector-go`, `google.golang.org/genai`, `go-pdf/fpdf`, `golang.org/x/sync/errgroup`
- **Primary Frontend Stack**: Flutter `3.38+` (Dart, Material 3, Web Speech API STT, MP3 TTS Audio, Responsive Desktop + Phone Mode) — *(with alternate Next.js 15 frontend in `frontend/`)*
- **Live Browser Automation**: Node.js `playwright-core` (`playwright-companion/`) + Chrome Extension (`browser-extension/`)
- **Data & AI Infrastructure**: Supabase (PostgreSQL + `pgvector` + Auth + Storage) / In-Memory RAG (`2,071` schemes, `13,644` chunks), **Groq Cloud (`openai/gpt-oss-120b`)**, Google Gemini API, and Ollama fallback

---

## 1. System Architecture

### 1.1 High-Level Component Diagram

```mermaid
flowchart LR
    U["Citizen / CSC Operator Browser"] --> FE["Next.js App Router Frontend"]
    FE -->|"Web Speech API / MediaRecorder"| VOICE["Voice Capture & TTS"]
    FE -->|"JWT Auth (Supabase JS)"| AUTH["Supabase Auth"]
    FE -->|"REST JSON & Multipart Uploads (Bearer JWT)"| API["Go Backend API (chi + net/http)"]

    subgraph GoBackend["Go Backend Services (backend/)"]
        API --> MW["JWT Auth & CORS Middleware"]
        MW --> H["HTTP Handlers"]
        H --> OCR["OCR & Cross-Doc Verifier"]
        H --> AGENT["Voice-to-Form Orchestrator"]
        H --> AUTO["Form Autofill & Risk Engine"]
        AGENT --> RAG["RAG Hybrid Retriever"]
        ING["CLI Ingestor (cmd/ingest)"] --> RAG
    end

    OCR -->|"Multimodal Vision + JSON Schema"| GEM["Google Gemini API (google.golang.org/genai)"]
    AGENT -->|"Audio STT + Grounded Generation"| GEM
    RAG -->|"EmbedContent (gemini-embedding-2, 1536d)"| GEM

    H -->|"pgxpool + pgvector-go"| PG["Supabase Postgres + pgvector"]
    OCR -->|"Private Object Upload / Signed Read"| ST["Supabase Storage (citizen-docs)"]
```

### 1.2 Core Design Principles
1. **Vault-First Autonomous Flow**: Document OCR happens *ahead of time* on upload. Extracted facts + provenance are persisted in Postgres (`citizen_documents` + `citizens.profile_data`). Voice requests query this vault *first* so the agent never asks twice for already-uploaded documents.
2. **Strict Grounding via RAG**: Official scheme rules live in `scheme_chunks` (`vector(1536)`). Every eligibility decision and benefit figure cites exact retrieved chunks.
3. **Structured Outputs Everywhere**: Both OCR extraction and Agent Orchestration use Gemini `ResponseMIMEType: "application/json"` + `ResponseSchema` so Go unmarshals deterministic structs rather than fragile regex over prose.
4. **Go Concurrency for CSC Batch Mode**: Batch uploads use bounded `errgroup` goroutines (`SetLimit(5)`) to OCR multiple citizen documents in parallel without overwhelming Gemini API rate limits.
5. **Frozen API Contract**: Frontend and Backend teams develop concurrently against the exact JSON contract in Section 7.

---

## 2. Go Backend Structure & Idiomatic Patterns

Because the Backend Lead is learning Go alongside RAG, the backend uses a clean, readable **Standard Go Project Layout** without heavy ORM magic or framework lock-in:

```text
backend/
├── cmd/
│   ├── api/
│   │   └── main.go              # HTTP server bootstrap, DB pool, Gemini client, graceful shutdown
│   └── ingest/
│       └── main.go              # CLI tool to chunk & embed scheme PDFs/Markdown into pgvector
├── internal/
│   ├── config/
│   │   └── config.go            # Strongly-typed env configuration loader
│   ├── middleware/
│   │   ├── auth.go              # Supabase JWT verification -> injects UserClaims into context.Context
│   │   └── cors.go              # CORS & request logging middleware
│   ├── models/
│   │   └── types.go             # Domain structs (Citizen, Document, Scheme, Application, VoiceTurn)
│   ├── store/
│   │   ├── postgres.go          # pgxpool init + pgxvector.RegisterTypes AfterConnect hook
│   │   ├── citizen_store.go     # Citizen & Document Vault SQL queries
│   │   ├── scheme_store.go      # Scheme catalog & pgvector similarity search queries
│   │   └── app_store.go         # Conversations & Applications SQL queries
│   ├── gemini/
│   │   └── client.go            # Wrapper around google.golang.org/genai (Embed, VisionOCR, Audio, ChatJSON)
│   ├── rag/
│   │   ├── chunker.go           # Section-aware text chunker with token overlap
│   │   └── retriever.go         # Query builder + hybrid pgvector search + citation formatting
│   ├── ocr/
│   │   ├── extractor.go         # Gemini Vision structured extraction + Aadhaar masking
│   │   └── verifier.go          # Cross-document consistency & expiry checks (pure Go rules)
│   ├── agent/
│   │   ├── orchestrator.go      # Intent routing, Vault-vs-Scheme diffing, max 3-4 follow-up questions
│   │   └── autofill.go          # Maps Vault + Profile + Voice Answers -> Scheme Form Schema + Risk Score
│   ├── pdf/
│   │   └── summary.go           # Generates clean printable PDF packet from ApplicationDraft
│   └── handler/
│       ├── health.go
│       ├── citizens.go
│       ├── documents.go
│       ├── schemes.go
│       ├── voice.go
│       ├── applications.go
│       └── csc.go
├── data/
│   └── schemes/                 # Seeded Markdown/PDF official scheme guidelines for cmd/ingest
├── go.mod
└── go.sum
```

### Key Go Packages
| Purpose | Package | Why Chosen |
|---|---|---|
| HTTP Router | `github.com/go-chi/chi/v5` | 100% compatible with standard `net/http`, clean URL params, composable middleware |
| Postgres Driver | `github.com/jackc/pgx/v5` (`pgxpool`) | Fastest native Go Postgres driver with JSONB & prepared statement support |
| Vector Types | `github.com/pgvector/pgvector-go` | Seamless `pgvector.NewVector([]float32)` binding inside `pgx` |
| Gemini SDK | `google.golang.org/genai` | Official unified Google GenAI Go SDK (`EmbedContent`, `GenerateContent`, structured schemas) |
| Batch Concurrency | `golang.org/x/sync/errgroup` | Safe bounded parallel execution with `context.Context` error propagation |
| JWT Verification | `github.com/golang-jwt/jwt/v5` | Lightweight verification of Supabase Auth JWT tokens (HS256/ES256 JWKS) |
| PDF Generation | `github.com/go-pdf/fpdf` | Pure Go zero-CGO PDF packet generation |

---

## 3. RAG Pipeline Specification

### 3.1 Ingestion Pipeline (`cmd/ingest`)
Run offline or via CI whenever scheme guidelines are added/updated:
1. **Source Parsing**: Read Markdown or PDF scheme documents from `backend/data/schemes/<scheme_slug>.md` (or `.pdf`). For scanned/complex PDFs, optionally pass the PDF once through Gemini Multimodal to normalize into clean section-headed Markdown.
2. **Section-Aware Chunking (`internal/rag/chunker.go`)**:
   - Split first by Markdown headings (`## Eligibility`, `## Exclusion Criteria`, `## Required Documents`, `## Benefits`, `## Application Process`).
   - Target chunk size: **~500 tokens (~2,000 chars)** with **~100 tokens (~400 chars) overlap** between consecutive chunks inside long sections.
   - Prepend structural breadcrumb to every chunk text before embedding, e.g.:
     `[Scheme: PM-KISAN | Level: Central | Section: Exclusion Criteria] ...`
3. **Embedding Generation**:
   - Call `client.Models.EmbedContent` using `GEMINI_EMBEDDING_MODEL` (default `gemini-embedding-2`, `OutputDimensionality: 1536`).
   - Note: `gemini-embedding-2` natively normalizes truncated dimensions (`768` / `1536`); if using `gemini-embedding-001` at reduced dimensions, normalize vector to unit L2 norm in Go before upsert.
4. **Idempotent Upsert into Supabase `pgvector`**:
   - Upsert scheme metadata into `schemes`, delete stale chunks for that `scheme_id`, and batch-insert `scheme_chunks` inside a `pgx` transaction.

### 3.2 Online Hybrid Retrieval (`internal/rag/retriever.go`)
When a user asks a question or gives a voice command:
1. **Context-Enriched Query String**: Combine the user's utterance with non-PII citizen attributes from the Vault (e.g., `"User query: Mujhe kisan yojana chahiye | State: MP | Occupation: Farmer | Landowner: true"`).
2. **Query Embedding**: Embed via `gemini-embedding-2` (`1536` dims).
3. **Hybrid SQL Search**:
   ```sql
   SELECT
       sc.id,
       s.slug,
       s.name_en,
       s.name_hi,
       sc.section_title,
       sc.content,
       1 - (sc.embedding <=> $1) AS similarity
   FROM scheme_chunks sc
   JOIN schemes s ON s.id = sc.scheme_id
   WHERE s.is_active = TRUE
     AND ($2 = '' OR s.state_code IN ('ALL', $2))
     AND ($3 = '' OR s.slug = $3)
   ORDER BY sc.embedding <=> $1
   LIMIT 8;
   ```
4. **Threshold Filtering**: Discard chunks with `similarity < 0.40` (configurable). If a specific scheme slug was detected by name/alias (e.g. `"PM Kisan"` -> `pm-kisan`), fetch both top vector chunks for `pm-kisan` *and* the structured `schemes.required_docs` + `schemes.eligibility_rules`.

### 3.3 Grounded Reasoning & Vault-First Orchestration
```mermaid
sequenceDiagram
    participant FE as Next.js Frontend
    participant API as Go API (/voice/turn)
    participant DB as Supabase Postgres + pgvector
    participant GEM as Gemini API

    FE->>API: POST /voice/turn (citizen_id, transcript, lang)
    API->>DB: Load Citizen Profile + Verified Vault Docs
    API->>GEM: EmbedContent(transcript + non-PII profile summary)
    GEM-->>API: query_vector [1536]
    API->>DB: pgvector <=> similarity search on scheme_chunks
    DB-->>API: Top 8 scheme chunks + structured scheme schemas
    API->>GEM: GenerateContent (System Rules + Chunks + Vault Snapshot + Transcript, JSON Schema)
    GEM-->>API: Structured AgentDecision (intent, reply_hi, reply_en, followups[<=4], matched_schemes, target_scheme)
    opt intent == APPLY_SCHEME and all required fields resolved
        API->>API: Run Autofill Engine (Vault + Profile + Answers -> FormDraft + RiskCheck)
        API->>DB: Upsert ApplicationDraft
    end
    API->>DB: Persist conversation turns
    API-->>FE: JSON response (reply, audio_text, follow_ups, autofill_draft)
```

---

## 4. Document Vault, OCR & Verification Engine

### 4.1 Upload & Extraction Flow
1. Frontend posts `multipart/form-data` (`file`, `expected_doc_type` optional, `consent_accepted=true`) to `POST /api/v1/citizens/{citizenId}/documents`.
2. Go validates MIME type (`image/jpeg`, `image/png`, `image/webp`, `application/pdf`) and size (`<= 10 MB`).
3. Go uploads raw bytes to Supabase Storage private bucket `citizen-docs` under `{owner_user_id}/{citizen_id}/{doc_uuid}.{ext}`.
4. Go sends bytes inline (`genai.Part` with MIME + bytes) to `GEMINI_GENERATION_MODEL` with strict JSON Schema output:
   - `detected_doc_type` (`aadhaar`, `bank_passbook`, `income_certificate`, `caste_certificate`, `land_record`, `ration_card`, `pan`, `domicile_certificate`, `other`)
   - `image_quality` (`good`, `blurry`, `partially_cropped`, `unreadable`)
   - `quality_reason`
   - `extracted_fields` (typed object: `full_name`, `father_or_spouse_name`, `dob`, `gender`, `masked_id_number`, `address`, `state`, `district`, `pincode`, `annual_income_inr`, `caste_category`, `bank_name`, `account_number`, `ifsc_code`, `khasra_number`, `land_area_hectares`, `issue_date`, `expiry_date`)
   - `field_confidences` (`map[string]float64`)
5. **PII Redaction Gate (`internal/ocr/extractor.go`)**:
   - Before storing JSON in Postgres or returning to client, run deterministic Go regex over `masked_id_number` and raw text to ensure any 12-digit Aadhaar pattern `\b\d{4}[\s-]?\d{4}[\s-]?\d{4}\b` is masked to `XXXX-XXXX-<last4>`.

### 4.2 Deterministic Cross-Document Verification (`internal/ocr/verifier.go`)
Pure Go functions inspect all documents belonging to `citizen_id` and compute `validation_warnings`:
- **Expiry Check**: If `expires_at` is before current date (or income certificate `issue_date` > 12 months old depending on state rule), emit `HIGH` warning: `"INCOME_CERTIFICATE_EXPIRED"`.
- **Name Mismatch Check**: Normalize spaces/case/common titles (`Shri`, `Smt`, `Kumari`) and compute token overlap / Levenshtein similarity between Aadhaar `full_name` and Bank Passbook `full_name`. If similarity `< 0.80`, emit `MEDIUM` or `HIGH` warning: `"NAME_MISMATCH_AADHAAR_BANK"`.
- **IFSC Format Check**: Validate `^[A-Z]{4}0[A-Z0-9]{6}$` on bank passbook extractions.
- **Image Quality Check**: If `image_quality != "good"`, emit `HIGH` warning: `"LOW_IMAGE_CLARITY"`.

### 4.3 Profile Merge Rule
When a user confirms a document (`PATCH /api/v1/documents/{docId}/verify`), Go merges verified fields into `citizens.profile_data` and updates `citizens.profile_provenance` (e.g., `"annual_income_inr": {"source_doc_id": "...", "doc_type": "income_certificate", "confidence": 0.94, "verified": true}`).

---

## 5. Voice Processing Architecture

| Mode | Path | How It Works | Best For |
|---|---|---|---|
| **Primary (Zero-Latency)** | Browser Web Speech API -> `POST /api/v1/voice/turn` | Next.js uses `SpeechRecognition` (`hi-IN` / `en-IN`), displays live transcript, sends final text to Go. | Fast, zero-cost streaming transcription in Chrome/Edge |
| **Audio Fallback (Robust)** | Browser `MediaRecorder` (`webm`/`wav`) -> `POST /api/v1/voice/turn-audio` | Go receives audio multipart file (`<= 10 MB`), passes audio bytes to `GEMINI_AUDIO_MODEL` for Hinglish/regional transcription + RAG response. | Safari/Firefox, noisy rural audio, mixed dialects |
| **Voice Output (TTS)** | Response `speech_text` -> Browser `window.speechSynthesis` | Next.js speaks `speech_text` (`hi-IN` voice) with one-tap Replay / Mute button. | Low-literacy accessibility |

---

## 6. Database Schema (Supabase PostgreSQL + `pgvector`)

Full DDL is provided in [`supabase/migrations/001_initial_schema.sql`](../supabase/migrations/001_initial_schema.sql).

```mermaid
erDiagram
    users_profile ||--o{ citizens : manages
    citizens ||--o{ citizen_documents : owns
    citizens ||--o{ conversations : participates
    citizens ||--o{ applications : submits
    schemes ||--o{ scheme_chunks : contains
    schemes ||--o{ applications : targets
    conversations ||--o{ conversation_turns : records

    users_profile {
        uuid id PK
        text role
        text full_name
        text csc_center_id
        text preferred_lang
    }
    citizens {
        uuid id PK
        uuid managed_by_user_id FK
        text full_name
        text phone
        text state_code
        text district
        jsonb profile_data
        jsonb profile_provenance
        boolean consent_given
    }
    citizen_documents {
        uuid id PK
        uuid citizen_id FK
        text doc_type
        text storage_path
        text ocr_status
        jsonb extracted_data
        jsonb field_confidences
        jsonb validation_warnings
        boolean is_verified_by_user
        date expires_at
    }
    schemes {
        uuid id PK
        text slug UK
        text name_en
        text name_hi
        text level
        text state_code
        jsonb required_docs
        jsonb form_schema
        jsonb eligibility_rules
    }
    scheme_chunks {
        uuid id PK
        uuid scheme_id FK
        int chunk_index
        text section_title
        text content
        vector embedding
    }
    applications {
        uuid id PK
        uuid citizen_id FK
        uuid scheme_id FK
        jsonb form_data
        jsonb field_provenance
        jsonb rejection_risks
        text risk_level
        text status
        text tracking_ref
    }
```

### Important Indexes
- `scheme_chunks`: `CREATE INDEX idx_scheme_chunks_embedding_hnsw ON scheme_chunks USING hnsw (embedding vector_cosine_ops);`
- `citizen_documents`: `CREATE INDEX idx_citizen_docs_citizen_id ON citizen_documents (citizen_id);`
- `applications`: `CREATE INDEX idx_applications_citizen_scheme ON applications (citizen_id, scheme_id);`

---

## 7. Frozen API Contract (Go Backend <-> Next.js Frontend)

All `/api/v1/*` endpoints require `Authorization: Bearer <supabase_access_token>` unless marked public.

### Standard Error Envelope
```json
{
  "error": {
    "code": "DOCUMENT_OCR_FAILED",
    "message": "Could not read uploaded image clearly.",
    "details": "image_quality=unreadable"
  }
}
```

### 7.1 Health & Schemes (Public / Authenticated)
- **`GET /healthz`**
  - `200 OK`: `{ "status": "ok", "db": "connected", "gemini": "configured" }`
- **`GET /api/v1/schemes`** *(Query params: `?state=MP&category=agriculture&q=kisan`)*
  - `200 OK`: `{ "schemes": [ { "id": "...", "slug": "pm-kisan", "name_en": "...", "name_hi": "...", "level": "central", "state_code": "ALL", "category": "agriculture", "benefit_summary_en": "...", "benefit_summary_hi": "...", "required_docs": ["aadhaar", "bank_passbook", "land_record"] } ] }`
- **`GET /api/v1/schemes/{slug}`**
  - `200 OK`: Full scheme detail including `form_schema` and `eligibility_rules`.

### 7.2 Citizens & Document Vault
- **`POST /api/v1/citizens`**
  - Request: `{ "full_name": "Ramesh Patel", "phone": "+919876543210", "state_code": "MP", "district": "Sehore", "consent_given": true }`
  - `201 Created`: `{ "citizen": { ... } }`
- **`GET /api/v1/citizens`** *(Returns self profile for citizen role, or full managed queue for `csc_operator` role)*
- **`GET /api/v1/citizens/{citizenId}`** *(Includes computed vault summary + doc count + risk summary)*
- **`PATCH /api/v1/citizens/{citizenId}`** *(Updates manual profile fields)*
- **`POST /api/v1/citizens/{citizenId}/documents`** *(Multipart form-data: `file`, optional `doc_type_hint`, `consent_given=true`)*
  - `201 Created`:
    ```json
    {
      "document": {
        "id": "uuid",
        "citizen_id": "uuid",
        "doc_type": "income_certificate",
        "ocr_status": "completed",
        "extracted_data": {
          "full_name": "Ramesh Patel",
          "annual_income_inr": 72000,
          "issue_date": "2026-03-10",
          "expires_at": "2027-03-09"
        },
        "field_confidences": { "full_name": 0.97, "annual_income_inr": 0.94 },
        "validation_warnings": [],
        "is_verified_by_user": false
      }
    }
    ```
- **`GET /api/v1/citizens/{citizenId}/documents`**
- **`PATCH /api/v1/documents/{docId}/verify`**
  - Request: `{ "is_verified_by_user": true, "overrides": { "annual_income_inr": 72000 } }`
  - Effect: Marks doc verified, re-runs cross-doc verifier, merges confirmed fields into `citizens.profile_data`.
- **`DELETE /api/v1/documents/{docId}`**

### 7.3 Voice-to-Form Conversational Agent
- **`POST /api/v1/voice/turn`**
  - Request:
    ```json
    {
      "citizen_id": "uuid",
      "conversation_id": "uuid-or-null",
      "transcript": "PM-KISAN ke liye apply kar do",
      "language": "hi-IN"
    }
    ```
  - `200 OK`:
    ```json
    {
      "conversation_id": "uuid",
      "intent": "APPLY_SCHEME",
      "reply_hi": "जी रमेश जी, आपके वॉल्ट में आधार, बैंक पासबुक और खतौनी पहले से मौजूद हैं। फॉर्म भरने से पहले बस 1 सवाल: क्या आपके परिवार में कोई सरकारी नौकरी में है या इनकम टैक्स भरता है?",
      "reply_en": "Your Aadhaar, Bank Passbook, and Land Record are already in your vault. Just 1 quick question before submitting: Does anyone in your family hold a government job or pay income tax?",
      "speech_text": "जी रमेश जी, आपके वॉल्ट में आधार, बैंक पासबुक और खतौनी पहले से मौजूद हैं...",
      "matched_schemes": [
        {
          "slug": "pm-kisan",
          "name_en": "PM-KISAN Samman Nidhi",
          "verdict": "NEEDS_INFO",
          "benefit_summary_hi": "₹6,000 प्रति वर्ष (3 किस्तों में)",
          "satisfied_docs_from_vault": ["aadhaar", "bank_passbook", "land_record"],
          "missing_docs": [],
          "citations": [
            { "chunk_id": "uuid", "section": "Eligibility & Exclusions", "snippet": "Institutional landholders and income tax payers are excluded..." }
          ]
        }
      ],
      "follow_up_questions": [
        {
          "field_key": "family_govt_employee_or_taxpayer",
          "question_hi": "क्या आपके परिवार में कोई सरकारी नौकरी में है या आयकर भरता है?",
          "question_en": "Is anyone in your family a government employee or income tax payer?",
          "answer_type": "boolean"
        }
      ],
      "application_draft": null
    }
    ```
- **`POST /api/v1/voice/turn-audio`**
  - Multipart form-data: `audio` (`.webm`/`.wav`), `citizen_id`, `conversation_id` (optional), `language`.
  - Same `200 OK` schema plus `"transcribed_text": "..."`.

### 7.4 Autonomous Form Autofill, Review & Submission
- **`POST /api/v1/applications/autofill`**
  - Request: `{ "citizen_id": "uuid", "scheme_slug": "pm-kisan", "conversation_id": "uuid-or-null", "extra_answers": {} }`
  - `200 OK`:
    ```json
    {
      "application": {
        "id": "uuid",
        "citizen_id": "uuid",
        "scheme_slug": "pm-kisan",
        "status": "ready",
        "risk_level": "LOW",
        "rejection_risks": [],
        "form_data": {
          "applicant_name": "Ramesh Patel",
          "aadhaar_masked": "XXXX-XXXX-4821",
          "bank_ifsc": "SBIN0004321",
          "bank_account_no": "30981234567",
          "khasra_number": "142/2",
          "land_area_hectares": 1.4,
          "family_govt_employee_or_taxpayer": false
        },
        "field_provenance": {
          "applicant_name": { "source": "vault:aadhaar", "confidence": 0.98, "verified": true },
          "bank_ifsc": { "source": "vault:bank_passbook", "confidence": 0.96, "verified": true },
          "khasra_number": { "source": "vault:land_record", "confidence": 0.93, "verified": true },
          "family_govt_employee_or_taxpayer": { "source": "voice_conversation", "confidence": 1.0, "verified": true }
        },
        "missing_required_fields": []
      }
    }
    ```
- **`GET /api/v1/applications`** *(Optional `?citizen_id=...&status=ready`)*
- **`GET /api/v1/applications/{appId}`**
- **`PATCH /api/v1/applications/{appId}`** *(Manual edits in preview UI before submit; recomputes `rejection_risks`)*
- **`POST /api/v1/applications/{appId}/submit`**
  - Runs final rejection-risk guard (blocks if `missing_required_fields` non-empty or unacknowledged `HIGH` risk unless override flag explicitly passed), calls `PortalSubmissionAdapter`, assigns `tracking_ref` (e.g., `JS-PMKISAN-2026-8419`), returns updated application.
- **`GET /api/v1/applications/{appId}/pdf`**
  - Returns `application/pdf` downloadable summary packet.

### 7.5 CSC / Jan Seva Kendra Batch Mode
- **`GET /api/v1/csc/dashboard`**
  - Returns operator KPIs (`total_citizens`, `ready_applications`, `submitted_applications`, `high_risk_alerts_caught`) and citizen queue rows with vault completeness & risk badges.
- **`POST /api/v1/csc/batch-upload`**
  - Multipart form-data: `citizen_id` (or `citizen_ids[]`) + `files[]` (up to 10 files).
  - Uses Go `errgroup` (concurrency limit 5) to upload & OCR all documents in parallel, returning per-file success/error and updated cross-doc warnings.

---

## 8. Security, Privacy & Configuration

1. **Aadhaar & PII Handling**: Never persist unmasked 12-digit Aadhaar numbers or raw OCR text containing Aadhaar numbers in Postgres or application logs.
2. **Row-Level Ownership Enforcement in Go**: Every handler reads `claims.UserID` and `claims.Role` from `context.Context`. A `citizen` user can only access their own `citizen` record; a `csc_operator` can only access `citizens` where `managed_by_user_id = claims.UserID`.
3. **Environment Safety**: All API keys (`GEMINI_API_KEY`, `SUPABASE_SERVICE_ROLE_KEY`, `SUPABASE_JWT_SECRET`) stay strictly on the Go backend (`.env`). Next.js only receives `NEXT_PUBLIC_SUPABASE_URL`, `NEXT_PUBLIC_SUPABASE_ANON_KEY`, and `NEXT_PUBLIC_API_BASE_URL`.
4. **Configurable Model IDs**: Model names (`GEMINI_GENERATION_MODEL`, `GEMINI_EMBEDDING_MODEL`, `GEMINI_EMBEDDING_DIM`) live in `config.go` so upgrading Gemini models requires zero code changes.


---

## 9. v2.0 Architecture & API Additions (Implemented)

### 9.1 Flutter Cross-Platform Frontend (`flutter_frontend/`)
- **Material 3 Responsive Shell** (`lib/main.dart`, `lib/theme/app_theme.dart`): Adaptive `NavigationRail` (desktop/web) and `NavigationBar` (mobile), compact mobile header, citizen switcher, and 11-language selector.
- **11-Language UI Localization** (`lib/l10n/app_strings.dart`): Dynamic localized strings for `hi-IN`, `en-IN`, `mr-IN`, `gu-IN`, `bn-IN`, `ta-IN`, `te-IN`, `kn-IN`, `pa-IN`, `ml-IN`, `or-IN`.
- **Voice Input & Output** (`lib/services/voice_input_web.dart`, `lib/services/voice_output_web.dart`): Browser `SpeechRecognition` for live STT + `Audio` streaming from `GET /api/v1/voice/tts` with `speechSynthesis` fallback.

### 9.2 Switchable AI Providers (`backend/internal/gemini/runtime.go`)
- Priority order in `cmd/api/main.go`:
  1. **Google Gemini** (`GEMINI_API_KEY`)
  2. **Groq Cloud** (`GROQ_API_KEY`, default `openai/gpt-oss-120b` via `https://api.groq.com/openai/v1/chat/completions` JSON mode)
  3. **Ollama** (`OLLAMA_BASE_URL`)
  4. **Local Hybrid RAG Fallback** (`DemoFallbackClient` over 2,071 schemes / 13,644 chunks)
- **Multi-Topic Memory Isolation** (`backend/internal/agent/topic_manager.go`, `orchestrator.go`): Archives `_problem_context`, `_intake_asked`, `_intake_answered`, and `_recommended_schemes` under `_topic_memories[prevSlug]` on topic pivots.

### 9.3 Live Browser Streaming & Control Endpoints
- **`GET /api/v1/voice/tts?lang=&text=`**: Streams synthesized `audio/mpeg` in the selected Indian language.
- **`POST /api/v1/applications/{appId}/portal-session/launch`**: Spawns `playwright-companion/src/pmkisanRunner.mjs` with `plan.json`, `liveFrame.jpg`, and `controlEvents.jsonl`.
- **`GET /api/v1/applications/{appId}/portal-session/frame`**: Streams live 5 FPS JPEG frames of the Playwright browser into the Flutter In-App Browser view.
- **`POST /api/v1/applications/{appId}/portal-session/control`**: Queues `scroll` (`delta_y`) and `click` (`x`, `y`), `text`, and `key` events from Flutter into the active Playwright session.

---

## 10. Universal Scheme-Aware JanSamarth Adaptive Engine (v2.1)

- **Multi-Scheme Configuration Registry** (`playwright-companion/src/schemeConfigs.mjs`, `backend/internal/portal/jansamarth.go`): Config-driven entries (`pm-mudra`, `pm-svanidhi`, `pmegp`, `kcc`, `aif`, `startup-india`, `pm-kisan`) holding landing URLs, eligibility branch radios, required canonical keys, conditional dependencies, and human verification barriers.
- **Multi-Signal Form Understanding** (`playwright-companion/src/formUnderstanding.mjs`): Document-order DOM traversal across Angular Material (`mat-select`, `mat-radio-group`, `mat-checkbox`) and native controls paired with `ariaSnapshot()` and CDP `Accessibility.getFullAXTree`, semantic domain classification, and barrier detection.
- **Strict Provenance Profile Mapper** (`playwright-companion/src/profileMapper.mjs`): Matches verified profile/business/user inputs and verified vault fields with weighted direct-label priority (`0.99` exact, `0.80-0.985` primary signal, `<=0.895` container headings), enforces `needs_manual_review` on unverified OCR extractions, and flags source disagreements as `conflict`.
- **Execution State Machine & Live Telemetry** (`playwright-companion/src/universalAgent.mjs`, `GET /api/v1/applications/{appId}/portal-session/status`): Executes `DISCOVERING -> IDENTIFYING_SCHEME -> INSPECTING_FORM -> MAPPING_FIELDS -> FILLING_FORM -> VERIFYING_FIELDS -> WAITING_FOR_USER / AUTHENTICATION_REQUIRED / COMPLETED / FAILED`, commits Indian currency inputs via `Tab` blur, halts cleanly on CAPTCHA/OTP/Login/Aadhaar/Consent/Submit, and surfaces live field status telemetry inside Flutter (`flutter_frontend/lib/screens/portal_assist_sheet.dart`). See [JANSAMARTH_RECONNAISSANCE.md](./JANSAMARTH_RECONNAISSANCE.md).
