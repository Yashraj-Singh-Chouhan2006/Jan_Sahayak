# Execution Plan & Go + RAG Learning Roadmap: JanSahayak

This plan coordinates parallel development between **Backend + RAG (Go)** and **Frontend + Voice UX (Next.js)** while serving as a practical learning path for building your first production-style **Go + RAG** backend.

---

## 1. Team Division & Git Branching Strategy

### 1.1 Ownership Split
| Track | Owner | Deliverables | Branch Prefix |
|---|---|---|---|
| **Backend, RAG & Data** | Backend Lead (You) | Supabase SQL schema, `cmd/ingest` RAG pipeline, Go REST API (`chi`), Gemini OCR & Agent Orchestrator, CSC batch concurrency, PDF export | `feat/backend-*` |
| **Frontend & Voice UX** | Frontend Partner | Next.js App Router UI, Supabase Auth login, Citizen Document Vault UI, Hindi/English Voice Orb (`Web Speech` + `MediaRecorder`), Form Preview & CSC Dashboard | `feat/frontend-*` |

### 1.2 Git Workflow for Clean Parallel Branches
Never commit directly to `main` once initial scaffolding is pushed. Always branch off `main` and merge via Pull Requests:

```bash
# 1. Partner clones the repo and checks out a dedicated branch
git clone https://github.com/Yasraj-Singh-Chouhan/Jan_Sahayak.git
cd Jan_Sahayak
git checkout -b feat/frontend-shell

# 2. Backend lead creates backend branch
git checkout -b feat/backend-foundation

# 3. Syncing with main before opening a PR
git fetch origin
git rebase origin/main
git push -u origin feat/backend-foundation
```

**Integration Rule**: `docs/TRD.md` Section 7 is the **Frozen API Contract**. If an endpoint field changes, update `docs/TRD.md` in the same PR and ping your partner immediately.

---

## 2. Go + RAG Learning Path (Built Into Your Milestones)

You do **not** need to memorize all of Go before writing code. Build these 5 modules in order—each milestone teaches one core Go idiom and one core RAG/AI engineering concept:

| Milestone | What You Build | Go Concept Learned | RAG / AI Concept Learned |
|---|---|---|---|
| **M1: Foundation** | `go.mod`, `config.go`, `chi` server, `GET /healthz`, Supabase `pgxpool` | Packages (`cmd/` vs `internal/`), structs, `context.Context`, error wrapping (`fmt.Errorf("...: %w", err)`), `pgxpool` | How PostgreSQL + `pgvector` stores dense float vectors alongside JSONB metadata |
| **M2: RAG Ingestor** | `cmd/ingest` + `internal/rag/chunker.go` + `GET /api/v1/schemes` | CLI flags, file I/O (`os.ReadFile`), slices & string builders, DB transactions (`pgx.Tx`) | Text chunking with overlap, calling `client.Models.EmbedContent` (`gemini-embedding-2`), cosine distance (`<=>`) & HNSW indexes |
| **M3: Document Vault & OCR** | `POST /citizens/{id}/documents`, `internal/ocr/extractor.go`, `verifier.go` | `multipart/form-data`, interfaces, `encoding/json` struct tags, regex masking | Multimodal Vision prompting + Gemini **Structured JSON Schema** outputs + deterministic cross-doc checks |
| **M4: Voice-to-Form Agent** | `POST /voice/turn`, `POST /voice/turn-audio`, `POST /applications/autofill` | Service composition, unit tests (`testing` + table-driven tests), clean error types | Hybrid vector+SQL retrieval, prompt grounding with citations, Vault-first state diffing (never re-asking uploaded docs!) |
| **M5: CSC Batch & PDF** | `POST /csc/batch-upload`, `GET /csc/dashboard`, `GET /applications/{id}/pdf` | **Goroutines & `errgroup`** (`SetLimit(5)`) for concurrent batch OCR, streaming PDF bytes (`http.ResponseWriter`) | Production latency optimization & pre-submission rejection-risk scoring |

---

## 3. Phased Execution Timeline (Hackathon Sprints)

### Phase 0: Environment & Repo Bootstrap (Day 1 — Morning)
- [ ] Install **Go (`1.23+`)** and **GitHub CLI (`gh`)** (if not installed).
- [ ] Create Supabase project: enable `vector` extension (`CREATE EXTENSION vector;`), run `supabase/migrations/001_initial_schema.sql`, create private storage bucket `citizen-docs`.
- [ ] Generate **Google Gemini API key** from Google AI Studio and populate `.env` from `.env.example`.
- [ ] Partner initializes Next.js app in `frontend/` on `feat/frontend-setup`.
- [ ] You initialize Go module in `backend/` (`go mod init github.com/<user>/jansahayak/backend`) on `feat/backend-foundation`.

### Phase 1: Supabase Connection & Hello Go Server (Day 1 — Midday)
- [ ] Implement `internal/config/config.go` (loads `.env` / environment variables cleanly).
- [ ] Implement `internal/store/postgres.go` with `pgxpool` + `pgxvector.RegisterTypes` in `AfterConnect`.
- [ ] Implement `internal/middleware/cors.go` and `internal/middleware/auth.go` (verifying Supabase JWT).
- [ ] Stand up `cmd/api/main.go` with `GET /healthz` and `GET /api/v1/schemes`.
- **Integration Gate 1**: Frontend calls `GET /healthz` and `GET /api/v1/schemes` from localhost:3000 with CORS passing.

### Phase 2: Scheme Seed Corpus & RAG Pipeline (Day 1 — Afternoon/Evening)
- [ ] Curate clean Markdown guidelines in `backend/data/schemes/` for **5 core schemes**:
  1. `pm-kisan.md` (PM-KISAN Samman Nidhi)
  2. `ladli-behna.md` (Mukhyamantri Ladli Behna Yojana)
  3. `ayushman-bharat.md` (Ayushman Bharat PM-JAY)
  4. `pm-mudra.md` (PM Mudra / MSME Micro-Enterprise Subsidy)
  5. `pm-awas-gramin.md` (PMAY-G Rural Housing)
- [ ] Build `internal/rag/chunker.go` (splits by `##` section headers + 500-token chunks with 100-token overlap + section breadcrumbs).
- [ ] Build `internal/gemini/client.go` wrapping `google.golang.org/genai` (`EmbedContent` & `GenerateContent`).
- [ ] Build `cmd/ingest/main.go` to populate `schemes` and `scheme_chunks` in Supabase `pgvector`.
- [ ] Build `internal/rag/retriever.go` and test 10 Hindi/Hinglish/English retrieval queries (`go test ./internal/rag/...`) verifying top-3 recall hits the right scheme section every time!
- **Integration Gate 2**: Running `go run ./cmd/ingest` populates all 5 schemes + embeddings; similarity queries return accurate chunks with citations.

### Phase 3: Pre-Uploaded Document Vault & Gemini Vision OCR (Day 2 — Morning)
- [ ] Implement Supabase Storage upload helper in Go (using Supabase Storage REST API with service role key).
- [ ] Implement `internal/ocr/extractor.go`: sends uploaded image/PDF to Gemini Vision with strict `ResponseSchema` returning `doc_type`, `image_quality`, `extracted_fields`, `field_confidences`.
- [ ] Add deterministic **Aadhaar masking** (`XXXX-XXXX-<last4>`) in Go before DB persistence.
- [ ] Implement `internal/ocr/verifier.go` (table-driven tests!):
  - Check expired certificates (`expires_at < time.Now()`).
  - Check name mismatch between Aadhaar and Bank Passbook.
  - Check valid Indian IFSC format (`^[A-Z]{4}0[A-Z0-9]{6}$`).
- [ ] Wire `POST /api/v1/citizens`, `POST /api/v1/citizens/{id}/documents`, `GET /api/v1/citizens/{id}/documents`, `PATCH /api/v1/documents/{id}/verify`.
- **Integration Gate 3**: Partner connects Document Vault UI! Upload sample Aadhaar + Bank Passbook + Income Certificate -> extracted JSON cards appear, user confirms -> `citizens.profile_data` updates automatically.

### Phase 4: Voice-to-Form RAG Agent & Autonomous Autofill (Day 2 — Afternoon/Evening)
- [ ] Implement `internal/agent/orchestrator.go`:
  - Loads `Citizen` profile + all verified `citizen_documents` into a compact `VaultSnapshot`.
  - Runs `rag.Retriever` on user transcript + profile summary.
  - Prompts Gemini with strict JSON Schema + explicit instruction: *"Do NOT ask for any document or fact already present in VaultSnapshot. Ask at most 3–4 simple Hindi/English follow-up questions only for missing eligibility gates."*
  - Handles `POST /api/v1/voice/turn` and `POST /api/v1/voice/turn-audio` (Gemini Multimodal Audio transcription fallback).
- [ ] Implement `internal/agent/autofill.go`:
  - Maps `citizens.profile_data` + `citizen_documents` + `conversation.collected_answers` into `schemes.form_schema`.
  - Attaches `field_provenance` (`vault:aadhaar`, `vault:land_record`, `voice_conversation`) and computes `rejection_risks`.
  - Wire `POST /api/v1/applications/autofill`, `PATCH /api/v1/applications/{id}`, `POST /api/v1/applications/{id}/submit`.
- **Integration Gate 4**: End-to-end voice command works! Citizen with pre-uploaded vault says *"PM-KISAN ke liye apply kar do"* -> 1 clarifying question -> instant pre-filled form preview with zero document re-uploads!

### Phase 5: CSC Batch Mode, PDF Export & Polish (Day 3 — Morning)
- [ ] Implement `POST /api/v1/csc/batch-upload` using `golang.org/x/sync/errgroup` (`g.SetLimit(5)`) to OCR multiple documents concurrently.
- [ ] Implement `GET /api/v1/csc/dashboard` aggregating queue status, vault completeness, and rejection risks.
- [ ] Implement `GET /api/v1/applications/{id}/pdf` using `go-pdf/fpdf` for clean downloadable application summary.
- [ ] Prepare realistic seeded test personas & synthetic test documents (never real citizen Aadhaar cards!):
  - **Ramesh Patel** (Complete valid vault -> fast green approval)
  - **Sunita Devi** (Name mismatch between Aadhaar & Bank Passbook -> catches `MEDIUM` rejection risk)
  - **Mohan Verma** (Expired income certificate -> catches `HIGH` rejection risk)

### Phase 6: Final Verification & Hackathon Demo Prep (Day 3 — Afternoon)
- [ ] Run full Go test suite (`go test -race ./...`) and build production binary (`go build ./cmd/api`).
- [ ] Rehearse the 3-minute live demo flow (script below) with backup screen recording.

---

## 4. 3-Minute Live Hackathon Demo Script

1. **Hook (20s)**: Show a traditional complex 30-field English scheme form vs. **JanSahayak**.
2. **Pre-Uploaded Document Vault (40s)**: Open **Ramesh's Document Vault**—already uploaded Aadhaar (masked `XXXX-XXXX-4821`), Bank Passbook, and Khatauni Land Record. Show extracted structured fields & confidence badges.
3. **One-Command Voice-to-Form Magic (60s)**:
   - Switch to Voice Copilot and speak in Hindi: *"Mujhe PM-KISAN ke liye apply karna hai."*
   - Show RAG retrieving official PM-KISAN rules + citing the guideline section.
   - Highlight the key differentiator: **JanSahayak does NOT ask for Aadhaar, Bank Passbook, or Land Record again**—it already pulled them from the Vault! It asks just 1 missing exclusion question in plain Hindi.
   - Answer by voice (*"Nahi, koi sarkari naukri mein nahi hai"*) -> instantly watch the official **PM-KISAN Form Preview** auto-populate with field provenance badges -> submit & download the PDF packet!
4. **CSC / Jan Seva Kendra Batch Mode (40s)**:
   - Switch to **CSC Operator Dashboard**.
   - Show bulk upload processing multiple docs concurrently (Go `errgroup`) and immediately flagging **Sunita's Aadhaar-vs-Passbook name mismatch** and **Mohan's expired Income Certificate** *before* portal rejection.
5. **Close (20s)**: Recap architecture (Go + `pgvector` RAG + Gemini Multimodal + Next.js + Supabase) and real-world impact.

---

## 5. Verification Checklist Before Submission
- [ ] `go vet ./...` and `go test -race ./...` pass cleanly.
- [ ] `cmd/ingest` runs idempotently without duplicate `scheme_chunks`.
- [ ] Zero raw 12-digit Aadhaar numbers appear in DB rows, API responses, or server logs.
- [ ] Pre-uploaded vault fields populate `ApplicationDraft` without re-prompting the user.
- [ ] Frontend `npm run build` / `tsc --noEmit` passes with zero errors.
- [ ] `.env` and API keys are NOT committed (`git status` verified against `.gitignore`).
