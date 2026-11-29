# JanSahayak Frontend (Next.js App Router)

Interactive workbench and citizen/CSC test console connected to the Go backend API (`http://localhost:8080` by default).

## Implemented Views (`src/app/page.tsx`)
1. **Voice Copilot & RAG**: Hindi (`hi-IN`) / English (`en-IN`) Web Speech API voice input, `MediaRecorder` audio fallback (`POST /api/v1/voice/turn-audio`), TTS playback (`speechSynthesis`), matched scheme cards with pre-uploaded vault indicators & RAG citations.
2. **Document Vault**: Upload Aadhaar, Bank Passbook, Land Record, Income Certificate once (`POST /api/v1/citizens/{id}/documents`), inspect OCR JSON + Aadhaar masking, verify/merge fields, and view cross-document warnings.
3. **Form Preview & PDF**: Auto-fill from Document Vault (`POST /api/v1/applications/autofill`), inspect field provenance badges, edit fields, submit application (`POST /api/v1/applications/{id}/submit`), and download PDF summary (`GET /api/v1/applications/{id}/pdf`).
4. **CSC Batch Dashboard**: Operator KPIs, applicant risk queue (`GET /api/v1/csc/dashboard`), and concurrent multi-file upload (`POST /api/v1/csc/batch-upload`).
5. **RAG Vector Explorer**: Direct similarity search tester (`GET /api/v1/rag/search`).

## Local Setup

```bash
cd frontend
npm install
npm run dev
```

On Windows PowerShell if `npm.ps1` is blocked by ExecutionPolicy, use `npm.cmd install` and `npm.cmd run dev`.
