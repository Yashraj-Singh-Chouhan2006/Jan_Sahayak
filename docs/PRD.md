# Product Requirements Document (PRD): JanSahayak

- **Product Name**: JanSahayak — Vernacular Voice-to-Form Welfare & Service Copilot
- **Version**: 2.0 (Flutter Multi-Language UI + Groq/Gemini Consultative Flow + In-App Live Browser)
- **Date**: 2026-12-06
- **Target Platforms**: Cross-Platform Flutter App (Web, Mobile Phone Mode, Windows Desktop) + Go Backend API + Playwright Companion

---

## 1. Executive Summary & Problem Statement

### 1.1 The Problem
Hundreds of millions of eligible Indian citizens miss out on central and state welfare entitlements—such as **PM-KISAN**, **Ladli Behna Yojana**, **Ayushman Bharat (PM-JAY)**, **PM-SVANidhi / MSME subsidies**, and **PM Awas Yojana**—due to four systemic barriers:
1. **Language & Literacy Friction**: Portals are English-first, text-heavy, and filled with bureaucratic terminology (*"landholding ceiling"*, *"self-declaration affidavit"*, *"EWS threshold"*).
2. **Fragmented Rules**: Eligibility conditions live inside 20–60 page government PDFs and state circulars across ministries.
3. **Repetitive Document & Form Fatigue**: Citizens must repeatedly locate, scan, and re-type the exact same Aadhaar, bank, caste, income, and land details across separate portals.
4. **High Rejection Rates at CSCs**: Local Common Service Centres (CSCs / Jan Seva Kendras) face manual typing mistakes, expired income certificates, and name mismatches across Aadhaar and bank passbooks, leading to silent rejections weeks later.

### 1.2 The Solution: "Upload Once, Speak Anywhere, Auto-Apply"
**JanSahayak** is a vernacular voice-first welfare copilot built around a **Persistent Citizen Document Vault**:
- **Pre-Uploaded Document Vault**: Citizens (or a CSC operator during onboarding) upload their documents *once* beforehand. Multimodal OCR + LLM extraction builds a verified, reusable **Citizen Profile & Document Vault**.
- **One-Command Autonomous Voice Application**: When a citizen speaks in Hindi, Hinglish, or English—*"PM-KISAN ke liye apply kar do"* or *"Mere liye kaunsi sarkari yojana hai?"*—the agent searches official scheme guidelines via **RAG**, cross-checks everything already stored in their **Document Vault**, asks **at most 3–4 simple follow-up questions** *only for information missing from the vault*, and auto-fills the official application form without asking for documents again.
- **CSC / Jan Seva Kendra Mode**: A batch-processing operator console with automated **Rejection Risk Pre-Checks** (mismatch, expiry, threshold checks) so operators process 5x more applicants with near-zero clerical errors.

---

## 2. Target Personas

### Persona 1: Rural / Semi-Urban Citizen ("Ramesh", 46, Small Farmer, Madhya Pradesh)
- **Comfort Level**: Speaks Hindi/regional dialect fluently; struggles with English web forms and small mobile keyboards.
- **Pain Point**: Already has Aadhaar, Bank Passbook, and Khatauni (land record) saved on his phone or scanned at a kiosk, but gets confused when portals ask him to type IFSC codes, Khasra numbers, and eligibility rules.
- **Goal**: Speak his request in Hindi and have the copilot handle scheme verification and form filling automatically using his pre-uploaded documents.

### Persona 2: Woman / Informal Worker Applicant ("Sunita", 32, Self-Employed Tailor, UP/MP)
- **Comfort Level**: Uses WhatsApp voice notes daily; comfortable reviewing simple Hindi/English cards.
- **Pain Point**: Unsure whether she qualifies for **Ladli Behna**, **PM Mudra**, or **Ayushman Bharat**, and doesn't know if her 2-year-old Income Certificate is still valid.
- **Goal**: Describe her household situation by voice, get plain-Hindi answers on exact benefits and missing/expired documents, and apply cleanly.

### Persona 3: CSC / Jan Seva Kendra Operator ("Vikram", Village-Level Entrepreneur)
- **Comfort Level**: Tech-savvy desktop user managing 25–50 applicants daily during scheme enrollment drives.
- **Pain Point**: Typing fields manually from blurry WhatsApp scans causes 15–25% application rejections (e.g., spelling mismatch between Aadhaar and Bank Passbook, wrong income bracket).
- **Goal**: Bulk-upload citizen documents, switch between citizen profiles quickly, spot rejection risks *before* submission, and generate ready-to-submit application packets in under 90 seconds per citizen.

---

## 3. End-to-End User Journeys

### Journey A: One-Time Document Vault Onboarding ("Upload Once")
1. Citizen (or CSC operator) opens **My Document Vault**.
2. Uploads photos/PDFs of existing documents: **Aadhaar Card**, **Bank Passbook**, **Income Certificate**, **Caste Certificate**, **Land Record (Khatauni / 7-12)**, **Ration Card**.
3. Backend OCR pipeline classifies each document, extracts normalized fields (e.g., Name, DOB, Masked Aadhaar `XXXX-XXXX-4821`, IFSC, Account No., Annual Income `₹72,000`, Certificate Issue/Expiry Date), and runs **Cross-Document Consistency Checks**.
4. Citizen reviews simple field cards and clicks/taps **"Confirm & Save to Vault"**.
5. The Citizen Profile + Document Vault is now persistent and reusable across *all* future applications.

### Journey B: Voice Discovery & Autonomous Application ("Apply Without Re-Uploading")
1. Citizen taps the Voice Orb and speaks in Hindi: *"Mujhe PM-KISAN ke liye apply karna hai"* (or *"Mere liye kaunsi yojana hai?"*).
2. **RAG Eligibility Engine** retrieves official guideline clauses for matching schemes from the vector store.
3. **Vault Diffing**: The agent compares scheme requirements against the citizen's **pre-uploaded Document Vault**:
   - Aadhaar? **Already in Vault** (Auto-linked)
   - Bank Passbook (IFSC + Account)? **Already in Vault** (Auto-linked)
   - Land Record (Khatauni)? **Already in Vault** (Auto-linked)
   - Missing fact not in docs? Only 1 question: *"Kya aapke parivar mein koi income tax bharta hai ya sarkari naukri mein hai?"*
4. Citizen replies by voice: *"Nahi, koi sarkari naukri mein nahi hai."*
5. Agent outputs:
   - Plain-Hindi explanation of benefit (**₹6,000/year in 3 installments**) citing official PM-KISAN guidelines.
   - **Pre-filled Official Form Preview** showing every field auto-populated with source tags (`From Aadhaar`, `From Bank Passbook`, `From Voice Answer`).
6. Citizen confirms (*"Haan, submit kar do"* or taps **Submit / Export Packet**), receives a downloadable official-format PDF summary and tracking reference.

### Journey C: CSC / Jan Seva Kendra Batch Workflow
1. Operator logs into **CSC Mode**.
2. Creates/selects Citizen #1, #2, #3 in the queue and bulk-uploads a folder of mixed documents.
3. Concurrent Go OCR workers classify, extract, and auto-flag risks:
   - Citizen #1: **Green (Low Risk)** — Ready for PM-KISAN & Ayushman Bharat.
   - Citizen #2: **Amber (Medium Risk)** — Bank Passbook name *"Sunita Devi"* vs Aadhaar *"Sunita Verma"* -> Operator alerted before submission.
   - Citizen #3: **Red (High Risk)** — Income Certificate expired 4 months ago; Income exceeds scheme cap.
4. Operator triggers one-click autofill across ready citizens and exports submission packets 5x faster.

---

## 4. Functional Requirements

### FR-1: Citizen Document Vault & Multimodal OCR (Priority: P0)
- **FR-1.1**: Support uploading JPEG, PNG, WebP, and PDF documents up to 10 MB per file.
- **FR-1.2**: Auto-classify document types (`aadhaar`, `pan`, `bank_passbook`, `income_certificate`, `caste_certificate`, `land_record`, `ration_card`, `domicile_certificate`, `photo`, `other`).
- **FR-1.3**: Extract structured JSON key-value pairs with per-field confidence (`0.0–1.0`).
- **FR-1.4**: Automatically mask sensitive Aadhaar numbers (`XXXX-XXXX-1234`) before persistent database storage and never log raw 12-digit Aadhaar numbers.
- **FR-1.5**: Detect image quality issues (blurry, cropped, unreadable) and document expiration (`expires_at < today`), surfacing actionable Hindi/English warnings.
- **FR-1.6**: Run cross-document consistency checks (Name similarity across Aadhaar & Bank Passbook, DOB mismatch, Address/State consistency) and expose warnings in both Citizen and CSC views.
- **FR-1.7**: Allow one-tap user confirmation or manual correction of extracted fields (`is_verified_by_user`).

### FR-2: Vernacular Voice Input & Output (Priority: P0)
- **FR-2.1**: Primary low-latency Hindi (`hi-IN`) and Indian English (`en-IN`) live transcription in the browser via Web Speech API, editable before/after send.
- **FR-2.2**: Audio recording fallback (`MediaRecorder`) uploaded to Go backend and transcribed via Gemini Multimodal Audio (supporting Hinglish and regional speech patterns where Web Speech fails).
- **FR-2.3**: Responses formatted in simple, jargon-free Hindi (Devanagari) AND English summary, with optional browser text-to-speech playback (`speechSynthesis` / audio button on every agent message).

### FR-3: RAG-Powered Conversational Eligibility Engine (Priority: P0)
- **FR-3.1**: Ingest official scheme guideline PDFs/Markdown documents into chunked vector records (`scheme_chunks`) in Supabase `pgvector`.
- **FR-3.2**: Seed MVP corpus with at least **5 high-impact schemes**:
  1. **PM-KISAN** (Pradhan Mantri Kisan Samman Nidhi — Central)
  2. **Ayushman Bharat — PM-JAY** (Health Cover — Central)
  3. **Mukhyamantri Ladli Behna Yojana** (State Welfare — MP reference)
  4. **PM Mudra Yojana / PMEGP MSME Subsidy** (Micro-enterprise credit/subsidy — Central)
  5. **PM Awas Yojana — Gramin (PMAY-G)** (Rural Housing — Central)
- **FR-3.3**: Perform hybrid retrieval (metadata filter by state/category + vector similarity) and attach source citations (`scheme_slug`, `section_title`, `chunk_id`) to every eligibility decision.
- **FR-3.4**: **Vault-First Diffing Rule**: Before asking *any* follow-up question or requesting *any* document, inspect the citizen's Document Vault and stored profile. Never ask for documents or facts already present and verified in the vault.
- **FR-3.5**: Cap clarifying follow-up questions to **3–4 concise questions** per eligibility flow, phrased in plain Hindi/English.
- **FR-3.6**: Output a structured eligibility verdict (`ELIGIBLE`, `CONDITIONALLY_ELIGIBLE`, `INELIGIBLE`, `NEEDS_INFO`), exact benefit breakdown, satisfied vault documents, missing documents, and exclusion alerts.

### FR-4: Zero-Typing Autonomous Form Autofill & Application Packet (Priority: P0)
- **FR-4.1**: Recognize direct voice commands (e.g., *"Apply for PM-KISAN"*, *"Ladli Behna form bhar do"*) and immediately construct an `ApplicationDraft` mapped to the target scheme's official `form_schema`.
- **FR-4.2**: Populate every form field from: (a) Document Vault extractions, (b) Verified Citizen Profile, (c) Conversation follow-up answers.
- **FR-4.3**: Display **Field Provenance & Confidence** badges next to each auto-filled field (e.g., `Verified from Aadhaar • 98%`, `From Voice Reply`, `Missing — Required`).
- **FR-4.4**: Run a **Pre-Submission Rejection Risk Check** before allowing final submission.
- **FR-4.5**: Generate a submission-ready **PDF Application Summary** + simulated official portal submission (`tracking_ref`, timestamp, status tracking) via a modular submission adapter.

### FR-5: CSC / Jan Seva Kendra Batch Dashboard (Priority: P1 — Core Hackathon Demo Mode)
- **FR-5.1**: Operator role switcher/login (`csc_operator`) displaying an applicant queue managed by that operator.
- **FR-5.2**: Batch document upload endpoint supporting concurrent processing of multiple citizen documents in parallel.
- **FR-5.3**: Queue table showing each citizen's Vault completeness (`4/5 docs`), matched eligible schemes, **Rejection Risk Badge** (`LOW`, `MEDIUM`, `HIGH`), and one-click **"Open Copilot / Auto-Fill"** action.
- **FR-5.4**: Operator efficiency summary cards (Applicants Processed, Avg Time to Fill, Risks Caught Before Submission).

---

## 5. Non-Functional Requirements

| Category | Requirement |
|---|---|
| **Performance / Latency** | Health & Vault reads < 200ms; Single document OCR < 4s; Concurrent batch 5 docs < 8s; RAG voice turn < 3s end-to-end. |
| **Grounding & Safety** | LLM responses must strictly ground scheme amounts, deadlines, and eligibility rules in retrieved RAG chunks; if guidelines lack an answer, state uncertainty explicitly. |
| **Privacy & Data Protection** | DPDP-aligned explicit upload consent flag; Aadhaar masked (`XXXX-XXXX-1234`) in DB and API responses; private Supabase Storage buckets accessed via signed URLs or authenticated backend proxy; zero sensitive PII in server logs. |
| **Accessibility** | Mobile-first responsive Citizen UI with minimum 16px body text, clear icon+label buttons, Devanagari + English bilingual toggle, audio readout support. |
| **Extensibility** | Scheme rules & forms stored declaratively in DB + RAG chunks so adding a 6th/10th scheme requires ingesting its PDF/Markdown without rewriting backend logic. |

---

## 6. Success Metrics (Hackathon & Pilot KPIs)

1. **Zero Redundant Prompts**: 100% of fields present in pre-uploaded vault documents are auto-populated without re-asking the citizen.
2. **Application Completion Time**: < 90 seconds from voice command (*"Apply for PM-KISAN"*) to verified, ready-to-submit application preview.
3. **Pre-Submission Rejection Catch Rate**: Successfully flags planted test errors (expired income certificate, Aadhaar-vs-passbook name mismatch, income above scheme threshold).
4. **RAG Grounding Accuracy**: 100% of scheme benefit figures and eligibility explanations trace back to ingested official guideline chunks.
5. **CSC Throughput**: Operator batch mode processes 5 citizen document sets concurrently in under 10 seconds.

---

## 7. Scope & Non-Goals (Hackathon MVP Boundaries)

### Included in MVP
- Pre-uploaded Citizen Document Vault with Gemini Vision OCR & cross-doc validation
- Hindi + English voice input (Web Speech API + Gemini Audio fallback) & TTS output
- Go backend with Supabase `pgvector` RAG over 5 seeded central/state welfare schemes
- Autonomous voice-to-form preview with provenance badges & downloadable PDF packet
- CSC Batch Operator Dashboard with Rejection Risk pre-check & concurrent batch upload

### Explicitly Out of Scope (Post-Hackathon Roadmap)
- Live production UIDAI Aadhaar biometric/OTP e-KYC (requires government AUA/KUA licensing)
- Direct live scraping/RPA submission into captcha-protected production government portals (mocked cleanly behind `PortalSubmissionAdapter` for future API Setu / DigiLocker / UMANG integration)
- Offline edge Whisper inference on feature phones / IVR telephony (future Twilio/Exotel voice-call adapter)


---

## 8. v2.0 Implemented Enhancements (Current Release)

1. **Consultative Problem-to-Apply Journey**:
   - Citizens can describe their life situation or problem naturally (e.g., *"मेरे पास दो बीघा जमीन है"*, *"Business shuru karna hai"*) without knowing scheme names.
   - JanSahayak asks 2–3 targeted clarifying questions, evaluates eligibility across **2,071+ MyScheme records**, presents numbered scheme recommendations (`1, 2, 3...`), asks which scheme to apply for, and auto-fills the application upon selection (`"1 me apply kar do"` or 1-tap **Auto-Apply**).
2. **Full 11-Language UI, Voice Input & Native MP3 Voice Output**:
   - Flutter frontend (`flutter_frontend/`) includes a **Big Center Animated Mic Button** (Web Speech API STT), full UI localization across 11 Indian languages (`app_strings.dart`), and automatic natural **MP3 TTS playback** via `/api/v1/voice/tts`.
   - AI responses are strictly in the selected target language without English/Hinglish mixing, kept short and to-the-point.
3. **Multi-Topic Memory Isolation**:
   - Switching between domains (e.g., Farmer → Education) archives prior topic context into `_topic_memories` so earlier schemes never bleed into new answers.
4. **In-App Live Browser & Interactive Auto-Fill (Desktop + Phone Mode)**:
   - Full-screen In-App Live Browser (`portal_assist_sheet.dart`) streams real-time Playwright browser frames with an animated orange mouse cursor (`#jansahayak-cursor`), visible search typing, 404 search fallback, auto-clicking "Apply" buttons, mouse-wheel scrolling, and tap/click forwarding.
   - Responsive **Phone Mode** provides dedicated `Live Browser` and `Fields (N)` tabs so mobile users get full-screen visibility.
