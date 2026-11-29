# JanSahayak Backend (Go + RAG + Gemini + Supabase)

This directory contains the complete Go backend (`cmd/api` HTTP server + `cmd/ingest` RAG chunk/embed CLI).

## Implemented Packages

- `cmd/api/main.go`: HTTP server bootstrap (`chi`), auto-ingests `data/schemes/*.md` on startup in dummy/demo mode.
- `cmd/ingest/main.go`: Standalone RAG ingestion CLI for Supabase `pgvector` (`scheme_chunks`).
- `internal/config/config.go`: Loads `.env` and runtime config (`PORT`, `DEMO_MODE`, `GEMINI_*`, `SUPABASE_*`).
- `internal/middleware/`: CORS (`cors.go`) and Supabase JWT auth (`auth.go`, with local `DEMO_MODE` role switching via `X-Demo-Role`).
- `internal/models/types.go`: Typed domain structs matching `docs/TRD.md`.
- `internal/rag/`: Section-aware Markdown chunker (`chunker.go`), hybrid retriever (`retriever.go`), and shared ingestor (`ingestor.go`).
- `internal/gemini/client.go`: `AIClient` interface + `LiveGeminiClient` (`google.golang.org/genai`) + deterministic `DemoFallbackClient`.
- `internal/ocr/`: Aadhaar 12-digit masking (`extractor.go`) + expiry, IFSC, image clarity, and cross-document name mismatch checks (`verifier.go`).
- `internal/agent/`: Vault-first form autofill + risk scoring (`autofill.go`) and conversational orchestrator (`orchestrator.go`).
- `internal/store/`: `Store` interface (`store.go`), seeded `MemoryStore` (`memory_store.go`), and Supabase `PostgresStore` (`postgres.go` with `pgx/v5` + `pgvector-go`).
- `internal/storage/storage.go`: `SupabaseStorage` REST object uploader + `MemoryObjectStorage`.
- `internal/pdf/summary.go`: Pure-Go PDF packet generator (`go-pdf/fpdf`).
- `internal/handler/`: All REST handlers implementing `docs/TRD.md` Section 7.

## Running Locally (Dummy Data / Zero-Config Mode)

```bash
cd backend
go run ./cmd/api
```

With no `.env` set, the server automatically starts in `DEMO_MODE=true` using `MemoryStore` (seeded with 3 demo citizens: Ramesh Patel, Sunita Devi, Mohan Verma + all 5 schemes auto-ingested into memory vectors).

## Running Against Live Supabase + Gemini

1. Run `supabase/migrations/001_initial_schema.sql` in your Supabase SQL Editor and create a private storage bucket `citizen-docs`.
2. Copy `../.env.example` to `../.env` and set `GEMINI_API_KEY` and `SUPABASE_*` credentials.
3. Ingest scheme guidelines into Supabase `pgvector`:
   ```bash
   go run ./cmd/ingest
   ```
4. Start the API server:
   ```bash
   go run ./cmd/api
   ```

## Tests

```bash
go test ./...
```
