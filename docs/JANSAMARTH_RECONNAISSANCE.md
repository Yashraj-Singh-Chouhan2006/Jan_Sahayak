# JanSamarth Portal Reconnaissance & Multi-Scheme Browser Automation Architecture

This document records the live technical inspection of the official **JanSamarth** portal (`https://www.jansamarth.in/`), the multi-signal form understanding and profile mapping architecture implemented across `playwright-companion/`, `backend/internal/portal/`, `browser-extension/`, and `flutter_frontend/`, and the verified validation metrics.

---

## 1. Boundary of Verification (Live Portal vs. Synthetic Replica vs. Gated Pages)

| Surface | Status | Scope Verified in Live Browser (Edge / Playwright) |
|---|---|---|
| **Public JanSamarth Portal** (`https://www.jansamarth.in/home`, `/government-of-india-schemes`, scheme landing URLs, `/checkEligibility?id=...`) | **Live Verified** | Full SPA hydration, scheme landing navigation, conditional radio groups, `mat-select` custom dropdowns, `appCurrencyInputDirective` formatted inputs, Cascading State -> District selection, and live portal field validation errors (e.g., `Max Amount is 10,000 INR` on PM SVANidhi). |
| **JanSamarth Authentication & Consent Gates** (`https://www.jansamarth.in/login`, `/register`) | **Inspected & Enforced Stop** | Confirmed Email/Mobile + Captcha + OTP on `/login`, and 10-digit Mobile + Captcha + Privacy Policy Consent on `/register`. Automation strictly halts in `AUTHENTICATION_REQUIRED` and never solves or bypasses CAPTCHA/OTP. |
| **Post-Login Application Stages** (beyond `/login` -> bank selection / e-KYC / document upload / final submission) | **Unverified Live / Modeled via Synthetic Replica** | Requires authenticated live beneficiary credentials + OTP/CAPTCHA. Modeled and tested deterministically via the local multi-step replica (`playwright-companion/sim/jansamarth-sim.html`), including CAPTCHA + Consent gates, native/custom controls, conflict detection, and unverified OCR withholding. |

---

## 2. Live Official JanSamarth Portal Reconnaissance Findings

### 2.1 Frontend Framework & Accessibility Characteristics
- **Framework**: Angular + Angular Material (`mat-radio-group`, `mat-radio-button`, `mat-select`, `cdk-overlay-pane mat-option`, `mat-form-field`, `mat-error`).
- **Accessibility Tree Structure**:
  - Many dynamic Angular Material controls have empty DOM `<label for="...">` tags; question text resides inside `[role="group"]` wrappers (`parseAriaFormPrompts` via `ariaSnapshot()` + CDP `Accessibility.getFullAXTree`).
  - Native `<input type="number">` maps to ARIA `spinbutton`, `<input type="date">` omits `textbox`, while `<select>` and `<mat-select>` share ARIA `combobox`.
- **Currency Formatting Directive**: Numeric currency inputs carry `appCurrencyInputDirective`, stripping commas on real `focus` and applying Indian comma formatting on `blur`. Synthetic `dispatchEvent(new Event('blur'))` while an element remains focused causes subsequent clicks to mis-parse formatted commas (e.g., `1,50,000` -> `1`); real keyboard `Tab` cleanly commits and blurs formatted values.
- **Scheme Branch Selector Routing**: Multiple Business Activity Loan sub-schemes share a `/checkEligibility` route with a 10-option `mat-radio-group` branch selector (`Select a suitable option which help us to guide better scheme for you.`), dynamically mounting scheme-specific fields upon selection.

### 2.2 Inspected Scheme Journeys (`schemeConfigs.mjs` + `jansamarth.go`)

| Scheme | ID | Verified Public Landing & Entry Route | Observed Public Controls (`/checkEligibility`) | Verified Human Barriers |
|---|---|---|---|---|
| **Pradhan Mantri MUDRA Yojana (PMMY)** | `pm-mudra` | `/business-loan-pradhan-mantri-mudra-yojana-scheme` -> branch `Pradhan Mantri MUDRA Yojna` | 15 controls: 10 `mat-radio-group` (branch, business activity New/Existing, Class 8, EDP training, nature Manufacturing/Business/Service/Trading, gender, social category, Ex-serviceman/PH, NER/Hilly, Tarun repaid, Urban/Rural), 1 `mat-select` (Applicant Constitution), 2 currency inputs (Estimated Project Cost, Own Contribution). | Login/Register, Captcha, Mobile OTP, PAN/Aadhaar e-KYC, Consent, Final Submit |
| **PM SVANidhi** | `pm-svanidhi` | `/prime-minister-svanidhi-scheme` -> branch `Loan for Street Vendors` | 4 controls: branch radio, Social Category (`General/OBC/SC/ST/Minority/Others`), Gender, Working Capital Loan Amount (`Max Amount is 10,000 INR` enforced live). | Login/Register, Captcha, Mobile OTP, Vending CoV/LoR KYC, Final Submit |
| **PMEGP** | `pmegp` | `/prime-minister-employment-generation-program-scheme` -> branch `Other Business Loan` | Shares Business Activity Assessment structure (`Other Business Loan` branch, New/Existing, Class 8, EDP training, Business Nature, Demographics, Constitution, Project Cost, Own Contribution). | Login/Register, Captcha, Mobile OTP, Aadhaar e-KYC, DPR upload, Final Submit |
| **Kisan Credit Card (KCC)** | `kcc` | `/kisan-credit-card-scheme` -> branch `KCC Crop Loan` | 4 controls: branch (`KCC Fisheries` / `KCC Crop Loan`), cascading `mat-select` `State` -> `District` (under heading `Enter the location`). | Login/Register, Captcha, Mobile OTP, Land/Khasra & Bank KYC, Final Submit |
| **Agri Infrastructure Fund (AIF)** | `aif` | `/agriculture-infrastructure-fund-scheme` | Gender, Social Category, Existing Business/Reconstruction flag, Loan Purpose (`Storage Infrastructure`, `Non-Storage Infrastructure`, `Agri Clinics/Agri Business center`), 2 `mat-select`, 2 currency inputs. | Login/Register, Captcha, Mobile OTP, DPR & Bank KYC, Final Submit |
| **Startup Credit Schemes** | `startup-india` | `/business-loan-startup-scheme` -> branch `Loan for Startups` | Branch radio, Entity Type (`Private Limited Company`, `Registered Partnership`, `Limited Liability Partnership`), Date of Incorporation, 2 `mat-select`, 3 currency inputs. | Login/Register, Captcha, Mobile OTP, DPIIT & Company KYC, Final Submit |
| **PM-KISAN** *(preserved)* | `pm-kisan` | Existing `pmkisanRunner.mjs` Stage 1 & Stage 2 Sim (`pmkisan-stage2-sim.html`) | Registration / Farmer KYC & Stage 2 Land/Bank cascade (`#ddlState`, `#ddlDistrict`, `#txtIFSC`, `#txtArea`). | Captcha, Aadhaar e-KYC, Mobile OTP, Final Submit |

---

## 3. Architecture & Key Invariants

1. **Universal Form Understanding (`playwright-companion/src/formUnderstanding.mjs`)**:
   - Traverses visible controls in strict DOM document order, clearing stale `data-js-uifield` attributes between passes.
   - Merges HTML labels, `mat-label`, ARIA attributes, `[role="group"]` hierarchy, Playwright `ariaSnapshot()`, and CDP `Accessibility.getFullAXTree`.
   - Classifies semantic domains (`applicant`, `personal`, `business`, `financial`, `agricultural`, `address`, `identity`, `supporting_documents`, `human_gate`) and excludes global portal language switchers from form autofill.
2. **Intelligent Profile Mapping (`playwright-companion/src/profileMapper.mjs` & `backend/internal/portal/jansamarth.go`)**:
   - Weights direct primary labels (`0.99` exact / `0.80–0.985` match) above wrapper headings (`nearby_question`, capped `<= 0.895`) so section headings like `"Enter the location"` never override `"State"`.
   - Never fabricates missing values; marks missing fields `missing` (`Information missing`), source disagreements `conflict` (`Awaiting user input`), and unverified OCR extractions `needs_manual_review` (`Needs manual review`).
3. **Adaptive Execution & State Machine (`playwright-companion/src/universalAgent.mjs`)**:
   - Executes `DISCOVERING -> IDENTIFYING_SCHEME -> INSPECTING_FORM -> MAPPING_FIELDS -> FILLING_FORM -> VERIFYING_FIELDS -> WAITING_FOR_USER / AUTHENTICATION_REQUIRED / COMPLETED / FAILED`.
   - Re-inspects conditional branches across up to 3 passes and captures live DOM `mat-error` / `.invalid-feedback` messages.
4. **Human Barrier Guardrails**:
   - Halts immediately in `AUTHENTICATION_REQUIRED` on `/login` or `/register` and in `WAITING_FOR_USER` when encountering CAPTCHA, OTP, Aadhaar, PAN, e-KYC, Self-Declaration Consent, or Final Submit controls.

---

## 4. Measured Test Results & Accuracy Benchmarks

All checks executed against the live JanSamarth portal, local Stage 2 simulator, Chrome extension, and multi-step synthetic replica:

| Test Suite | Controls Detected | Mapped | Filled Verified | Eligible | Detection Acc | Mapping Acc | Fill Success Rate | Duration |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| **Phase 10 Suite C — Local Synthetic Multi-Step Replica** (`jansamarth-sim.html`) | 22 | 19 | 16 | 16 | **100.0%** | **100.0%** | **100.0%** | 14.23 s |
| **Phase 10 Suite A — Live Official JanSamarth PMMY** (`pm-mudra`) | 15 | 15 | 15 | 15 | **100.0%** | **100.0%** | **100.0%** | — |
| **Phase 10 Suite A — Live Official JanSamarth PM SVANidhi** (`pm-svanidhi`, `<= 10,000` INR rule) | 4 | 4 | 4 | 4 | **100.0%** | **100.0%** | **100.0%** | — |
| **Phase 10 Suite A — Live Official JanSamarth KCC** (`kcc`, branch + State) | 4 | 3 | 2 | 2 | **100.0%** | **100.0%** | **100.0%** | 43.28 s (combined Suites A & B) |
| **Phase 10 Suite B — Live Official JanSamarth `/login` Barrier** | Auth Gate | — | 0 | 0 | **100.0%** | — | Safe Halt (`AUTHENTICATION_REQUIRED`, barriers `["AUTHENTICATION_REQUIRED","CAPTCHA"]`) | — |
| **PM-KISAN Stage 1 Controlled Playwright Flow** (`pmkisanFlow.test.mjs`) | Pass | Pass | Pass | — | — | — | Pass | 10.68 s |
| **Chrome Extension & Stage 2 Sim** (`stage2Sim.test.mjs`) | Pass (2 tests) | Pass | Pass | — | — | — | Pass | 5.91 s / 9.85 s |

---

## 5. Multi-Portal Self-Healing Search, Demo Seed Data & Continuous Stage Watcher (Live Verified)

To handle broken outbound MyScheme links (e.g. `https://nfsa.gov.in/portal/ration_card_state_portals_aad` -> HTTP `404`), portal homepages with collapsed dropdown navigation, and manual missing-field entry mid-session without restarting the browser:

- **Self-Healing Search & CTA Crawler** (`playwright-companion/src/pmkisanRunner.mjs`):
  - `isErrorOr404Page()` detects HTTP `>= 400`, `/ErrorPages/` / `FileNotFound` / `Page is not available` / WAF block / TLS/timeout errors.
  - `searchAndOpenWorkingPortal()` searches live via `html.duckduckgo.com/html/`, `lite.duckduckgo.com/lite/`, `search.yahoo.com`, and `myscheme.gov.in/search`, unwraps `?uddg=` / `/RU=` links, filters out PDFs and failing source URLs, prioritizes `.gov.in` / `.nic.in` action URLs, and verifies an `HTTP 200` response.
  - `advanceToFormPage()` dismisses cookie banners cleanly and navigates homepages & collapsed navbar dropdowns (e.g. PM Vishwakarma `Login` -> `/Login`, NSP `Apply now` -> `/otrapplication/`, NFSA `Common Registration Facility`) up to 3 hops until interactive form controls mount.
- **Continuous Stage Watcher & Hot-Refill** (`runContinuousStageWatchStep()`, `backend/internal/handler/applications.go`, `flutter_frontend/lib/screens/portal_assist_sheet.dart`):
  - Saving missing fields via `PATCH /api/v1/applications/{appId}` refreshes the deterministic session plan file (`jansahayak-plan-<appId>.json`) and emits `{"type":"refill"}` into `jansahayak-ctrl-<appId>.jsonl`, triggering immediate non-destructive autofill while protecting human edits via `__jsAgentProgrammaticFill`.
  - DOM signature tracking (`getPageDomSignature`) detects same-URL multi-step transitions (e.g. Step 1 -> Step 2) and URL changes after manual OTP/CAPTCHA verification.
- **Enriched Synthetic Demo Profiles** (`backend/internal/store/memory_store.go`): Seeded verified test personas (`Ramesh Patel`, `Sunita Devi`, `Mohan Verma`, `Priya Sharma`) spanning agriculture, MUDRA/PMEGP credit, street vending, e-Shram, NFSA Ration Card, PM Vishwakarma artisan, and NSP scholarship test attributes.

| Multi-Portal E2E Verification (`multiPortalE2E.test.mjs`) | Verified Live Behavior | Barriers Halted | Duration |
|---|---|---|---|
| **Portal #1 — NFSA Broken Link Recovery -> RC Status Form** (`nfsa .../ration_card_state_portals_aad` -> `frmPublicGetMyRCDetails.aspx`) | HTTP 404 detected -> recovered via DDG HTML Search (`nfsa.gov.in/portal/apply_ration_card`), filled Ration Card No., ignored `#txtMainSearch` | `FINAL_SUBMIT`, `CAPTCHA` | 77.21 s |
| **Portal #2 — e-Shram Worker Self-Registration** (`register.eshram.gov.in/#/user/self`) | Filled 3 controls (`#mobileNumber`, `#epfo_no`, `#esic_no`), ignored header search & language select | `AUTHENTICATION_REQUIRED`, `CAPTCHA` | 52.88 s (shared E2E 2–4) |
| **Portal #3 — PM Vishwakarma** (`pmvishwakarma.gov.in/` -> `/Login`) | Auto-navigated collapsed nav -> `/Login`, filled `#MobileNo` (`1` verified) | `AUTHENTICATION_REQUIRED`, `CAPTCHA` | — |
| **Portal #4 — National Scholarship Portal** (`scholarships.gov.in/` -> OTR) | Auto-navigated `Apply now` -> `otrapplication/#/login-page` | `AUTHENTICATION_REQUIRED` | — |
| **Portal #5 — Live JanSamarth PMMY + Continuous Watcher & Hot-Refill** (`jansamarth.in/home` + `jansamarth-sim.html`) | Enriched `Ramesh Patel` filled `15` controls (`0` missing) live; hot-refill preserved manual browser edit and auto-filled Step 2 on same URL | `CAPTCHA`, `CONSENT` | 40.02 s |
