# JanSahayak: Vernacular Voice-to-Form Welfare & Service Copilot

> **Upload your documents once. Speak your need in Hindi or your regional language. Watch JanSahayak verify your eligibility via RAG and auto-fill official scheme applications without asking for the same documents again.**

---

## The Problem
Millions of eligible Indian citizens miss out on central and state welfare schemes (such as **PM-KISAN**, **Ladli Behna**, **Ayushman Bharat**, and **MSME subsidies**) because portals are text-heavy, fragmented across ministries and states, and require repeatedly deciphering complex eligibility PDFs and re-typing the same identity/bank/income details.

## The Solution
**JanSahayak** combines three core pillars:
1. **Persistent Citizen Document Vault ("Upload Once, Apply Everywhere")**: Citizens (or CSC operators) upload existing IDs and certificates beforehand (Aadhaar, Bank Passbook, Income Certificate, Caste Certificate, Land Records). Gemini Multimodal OCR extracts structured fields, verifies cross-document consistency, masks sensitive IDs, and stores a reusable citizen profile.
2. **RAG-Powered Conversational Eligibility Engine**: Retrieval-Augmented Generation over official scheme guidelines (`pgvector` + Gemini Embeddings) explains benefits, cites official rules in plain Hindi/English, and asks only the 3–4 follow-up questions *not already answered by the Document Vault*.
3. **Zero-Typing Autonomous Form Autofill & CSC Batch Mode**: When a citizen says *"PM-KISAN ke liye apply kar do"*, JanSahayak autonomously pulls from the pre-uploaded Document Vault, flags any expired/mismatched documents before submission, and generates a clean, submission-ready application preview & PDF packet. Includes a **CSC / Jan Seva Kendra Mode** for operators to process citizen batches 5x faster.

---

## Tech Stack

| Layer | Technology | Responsibility |
|---|---|---|
| **Frontend** | Next.js (App Router), React, TypeScript, Tailwind CSS | Citizen Voice UI, Document Vault UI, Form Preview, CSC Batch Dashboard |
| **Voice Input/Output** | Web Speech API (`hi-IN` / `en-IN`) + `MediaRecorder` audio fallback | Live Hindi/English STT, Gemini Multimodal Audio fallback, TTS playback |
| **Backend API & RAG** | **Go (`1.23+`)**, `chi`, `pgx/v5`, `pgvector-go`, `errgroup` | REST API, JWT auth, Document OCR orchestration, RAG ingestion & hybrid search, Agentic Voice-to-Form engine |
| **AI / LLM / Embeddings** | **Google Gemini API** (`google.golang.org/genai`) | Multimodal OCR, structured JSON extraction, audio transcription, `gemini-embedding-2` (`1536`-dim), grounded RAG generation |
| **Database, Vector & Storage** | **Supabase** (PostgreSQL + `pgvector` + Auth + Storage) | Relational citizen/application data, HNSW vector search on scheme chunks, private encrypted document storage |

---

## Documentation
- **[Product Requirements Document (PRD)](./docs/PRD.md)** — Personas, user journeys, Document Vault + voice-command workflow, functional/non-functional requirements, metrics, and scope.
- **[Technical Requirements Document (TRD)](./docs/TRD.md)** — Architecture diagrams, Go package layout, RAG ingestion & retrieval pipeline, OCR cross-verification rules, Supabase `pgvector` schema, and frozen REST API contract.
- **[Execution Plan & Learning Roadmap](./docs/EXECUTION_PLAN.md)** — Phased hackathon sprints, Go + RAG step-by-step learning path, team branching strategy, and demo script.

---

## Repository Structure

```text
.
├── docs/
│   ├── PRD.md                     # Product Requirements Document
│   ├── TRD.md                     # Technical Architecture & API Contract
│   └── EXECUTION_PLAN.md          # Hackathon Execution Plan & Go/RAG Roadmap
├── backend/                       # Go API server, RAG ingestor, OCR & Agent services
├── frontend/                      # Next.js App Router web app (Citizen & CSC modes)
├── supabase/
│   └── migrations/
│       └── 001_initial_schema.sql # PostgreSQL + pgvector + schema starter
├── .env.example                   # Shared environment variable template
└── .gitignore
```

---

## Team Collaboration & Branching Workflow

| Role | Owner | Focus Area | Primary Branch Prefix |
|---|---|---|---|
| **Backend & RAG** | Backend Lead | Go REST API, `cmd/ingest`, `pgvector` RAG, Gemini OCR, Supabase | `feat/backend-*` |
| **Frontend & Voice UX** | Frontend Partner | Next.js UI, Web Speech Voice Orb, Document Vault UI, CSC Dashboard | `feat/frontend-*` |

```bash
# Partner quickstart to clone and create a feature branch
git clone https://github.com/Yasraj-Singh-Chouhan/Jan_Sahayak.git
cd Jan_Sahayak
git checkout -b feat/frontend-setup
```

See [`docs/EXECUTION_PLAN.md`](./docs/EXECUTION_PLAN.md) for the complete setup instructions and integration checkpoints.
