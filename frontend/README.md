# JanSahayak Frontend (Next.js + Voice UI + CSC Dashboard)

This directory is reserved for the **Frontend Partner** (`feat/frontend-*` branches).

## Responsibilities
- **Citizen Mode**:
  - Hindi / English Voice Orb (Browser `Web Speech API` + `MediaRecorder` audio fallback)
  - Conversational Eligibility Cards with RAG guideline citations & audio readout (`speechSynthesis`)
  - **My Document Vault** (Upload Aadhaar, Bank Passbook, Income/Caste/Land certificates beforehand -> review & verify extracted OCR fields once)
  - **Zero-Typing Form Preview** showing field provenance badges (`From Aadhaar`, `From Bank Passbook`, `From Voice`) + PDF download & Submit
- **CSC / Jan Seva Kendra Mode**:
  - Citizen directory & active citizen switcher
  - Concurrent batch document upload (`POST /api/v1/csc/batch-upload`)
  - Pre-submission Rejection Risk badges (`LOW`, `MEDIUM`, `HIGH`)

## API Contract & Setup
1. See [`../docs/TRD.md`](../docs/TRD.md) Section 7 for the **Frozen API Contract**.
2. Create your Next.js app in `frontend/`:
   ```bash
   npx create-next-app@latest . --typescript --tailwind --eslint --app
   ```
3. Copy `../.env.example` values for `NEXT_PUBLIC_*` into `frontend/.env.local`.
