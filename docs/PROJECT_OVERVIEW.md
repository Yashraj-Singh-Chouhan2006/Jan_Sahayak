# JanSahayak — Project Overview

> **Vernacular Voice-First Welfare & Auto-Apply Copilot for Indian Citizens and CSC Operators**
> *Speak your situation in your language → Answer 2–3 quick questions → Discover eligible government schemes across 2,071+ MyScheme records → Auto-fill & apply via Live In-App Browser.*

---

## 1. What JanSahayak Does

Millions of eligible Indian citizens miss central and state welfare schemes (such as **PM-KISAN**, **Ayushman Bharat**, **PM-MUDRA**, **PM Awas Yojana**, **Ladli Behna**, and state scholarships) due to English-heavy portals, fragmented eligibility PDFs, and repetitive document entry.

**JanSahayak** solves this end-to-end:
1. **Consultative Voice-First Discovery (11 Indian Languages)**:
   - Citizens speak or type their personal situation (e.g., *"मेरे पास दो बीघा जमीन है"*, *"Meri fasal kharab ho gayi"*, *"Padhai ke liye madad chahiye"*).
   - The AI asks 2–3 short clarifying questions, checks eligibility across **2,071+ schemes** (`2,066` MyScheme records + `5` flagship Markdown schemes = `13,644` RAG chunks), recommends the best matching schemes, and asks which one to apply for.
   - Replies are generated in **100% pure target language** and spoken aloud via natural **Multilingual MP3 TTS** (`/api/v1/voice/tts`).
2. **Multi-Topic Memory Isolation**:
   - Switching topics (e.g., Farmer schemes → Education/Scholarship) archives the previous topic's context into `_topic_memories` and isolates conversation history so old topics never pollute new queries.
3. **Persistent Citizen Document Vault ("Upload Once, Apply Everywhere")**:
   - Citizens upload Aadhaar, Bank Passbook, Income/Caste Certificates, Land Records, etc. once.
   - Raw files are encrypted at rest with **AES-256-GCM**, sensitive Aadhaar numbers are masked (`XXXX-XXXX-4821`), and cross-document checks catch expired certificates, invalid IFSCs, and name mismatches before submission.
4. **Autonomous Form Autofill, PDF Packets & In-App Live Browser**:
   - Selecting a scheme (`"1 me apply kar do"` or tapping **Auto-Apply**) immediately creates an auto-filled application draft and printable A4 PDF packet.
   - Clicking **Open Real Portal & Auto-Fill** launches a **Live In-App Browser** (powered by Playwright + Go frame streaming) that searches the scheme, visibly types with an animated cursor (`#jansahayak-cursor`), clicks the working portal link, and auto-fills safe fields while pausing at OTP/CAPTCHA/Final Submit human gates.

---

## 2. Repository Architecture

| Directory | Stack | Purpose |
|---|---|---|
| `backend/` | **Go `1.27+`**, `chi/v5`, `pgx/v5`, `pgvector-go`, `fpdf` | REST API (`:8080`), Hybrid RAG (BM25 + Vector), Switchable AI (**Groq `openai/gpt-oss-120b`**, Gemini, Ollama, Local Fallback), OCR & Cross-Doc Verifier, PDF Generator, JanSamarth & PM-KISAN Portal Adapters (`backend/internal/portal/`), and Live Browser Telemetry Launcher |
| `flutter_frontend/` | **Flutter `3.50+`** (Dart, Material 3, Web/Mobile/Desktop) | Primary responsive UI (`:3005`) with Big Center Mic (`SpeechRecognition`), 11-Language UI (`app_strings.dart`), Multilingual TTS Player, Document Vault, 2,071+ Schemes Explorer, JanSamarth Multi-Scheme Co-Pilot, and Streamed Live Browser (`portal_assist_sheet.dart`) |
| `frontend/` | **Next.js 15**, React 19, TypeScript | Alternate web UI (`:3000`) |
| `playwright-companion/` | **Node.js**, `playwright-core` | Config-driven multi-scheme browser automation (`universalAgent.mjs`, `formUnderstanding.mjs`, `profileMapper.mjs`, `schemeConfigs.mjs`, `pmkisanRunner.mjs`) supporting official **JanSamarth** (`PMMY / MUDRA`, `PM SVANidhi`, `PMEGP`, `KCC`, `AIF`, `Startup`) and **PM-KISAN** Stage 1 / Stage 2 Sim (`jansamarth-sim.html`, `pmkisan-stage2.html`), live frame streaming, and strict human-barrier halts |
| `browser-extension/` | Chrome Extension (`0.3.1`, Manifest V3) | Optional Chrome extension for localhost-handoff autofill across `pmkisan.gov.in`, `jansamarth.in`, and local simulators (`mat-select`, `mat-radio-group`, native controls) |
| `supabase/` | PostgreSQL + `pgvector` SQL migrations | Production schema, HNSW vector index, RLS policies, and portal state machine |

---

## 3. Supported Languages (11 Indian Languages)
`hi-IN` (Hindi), `en-IN` (English India), `mr-IN` (Marathi), `gu-IN` (Gujarati), `bn-IN` (Bengali), `ta-IN` (Tamil), `te-IN` (Telugu), `kn-IN` (Kannada), `pa-IN` (Punjabi), `ml-IN` (Malayalam), `or-IN` (Odia).

---

## 4. Quick Start (Local Demo Mode)

### Prerequisites
- Go `1.23+` (tested with `1.27.4`)
- Node.js `20+` (tested with `24.12.0`)
- Flutter `3.38+`

### Run Commands
1. **Backend (`http://127.0.0.1:8080`)**:
   ```powershell
   cd backend
   $env:CORS_ALLOWED_ORIGINS="http://localhost:3000,http://127.0.0.1:3000,http://localhost:3005,http://127.0.0.1:3005"
   go run ./cmd/api
   ```
   *(Auto-ingests 2,071 schemes into memory store; uses `GROQ_API_KEY` or `GEMINI_API_KEY` from `.env` if set, otherwise runs with local hybrid RAG.)*

2. **Playwright Companion Setup & Tests**:
   ```powershell
   cd playwright-companion
   npm install
   node --test test/pmkisanFlow.test.mjs test/stage2Sim.test.mjs test/universalJanSamarth.test.mjs
   ```

3. **Flutter Web Frontend (`http://localhost:3005`)**:
   ```powershell
   cd flutter_frontend
   flutter pub get
   flutter build web --no-pub --dart-define=API_BASE_URL=http://127.0.0.1:8080
   ```
   Serve `flutter_frontend/build/web` on port `3005` (or run `flutter run -d chrome --dart-define=API_BASE_URL=http://127.0.0.1:8080`).

See [JANSAMARTH_RECONNAISSANCE.md](./JANSAMARTH_RECONNAISSANCE.md) for live portal reconnaissance findings, supported scheme journeys, and verified multi-scheme accuracy metrics.
