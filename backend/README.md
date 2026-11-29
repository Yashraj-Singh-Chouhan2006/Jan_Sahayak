# JanSahayak Backend (Go + RAG + Gemini + Supabase)

This directory will hold the Go API server (`cmd/api`) and RAG scheme ingestion CLI (`cmd/ingest`).

## Planned Module Layout

Refer to [`../docs/TRD.md`](../docs/TRD.md) Section 2 and [`../docs/EXECUTION_PLAN.md`](../docs/EXECUTION_PLAN.md) Section 2 for the complete architecture and Go + RAG learning milestones.

## Quickstart (Once Go is Installed)

```bash
cd backend
go mod init github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend

# Core dependencies
go get github.com/go-chi/chi/v5
go get github.com/jackc/pgx/v5
go get github.com/pgvector/pgvector-go
go get github.com/pgvector/pgvector-go/pgx
go get google.golang.org/genai
go get github.com/golang-jwt/jwt/v5
go get github.com/go-pdf/fpdf
go get golang.org/x/sync/errgroup
```

Copy `../.env.example` to `../.env` (or `backend/.env`) and fill in your `GEMINI_API_KEY` and `SUPABASE_*` credentials before running:

```bash
# 1. Ingest scheme guidelines into Supabase pgvector
go run ./cmd/ingest

# 2. Start the Go API server
go run ./cmd/api
```
