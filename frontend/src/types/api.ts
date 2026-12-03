export type DemoRole = "citizen" | "csc_operator";

export interface AuthUser {
  user_id: string;
  role: DemoRole | "admin";
  email?: string;
  phone?: string;
}

export interface FirebasePublicConfig {
  enabled: boolean;
  apiKey?: string;
  authDomain?: string;
  projectId?: string;
  appId?: string;
}

export interface AuthConfigResponse {
  auth_modes: string[];
  otp_length: number;
  demo_mode: boolean;
  firebase: FirebasePublicConfig;
  demo_accounts: Array<{
    label: string;
    phone: string;
    role: DemoRole;
  }>;
}

export interface SendOTPResponse {
  challenge_id: string;
  phone: string;
  role: DemoRole;
  otp_length: number;
  expires_in_seconds: number;
  delivery_channel: string;
  dev_otp?: string;
}

export interface AuthSessionResponse {
  access_token: string;
  token_type: string;
  expires_in: number;
  auth_provider: string;
  user: AuthUser;
  citizen: CitizenSummary | null;
  citizens: CitizenSummary[];
}

export interface AuthMeResponse {
  user: AuthUser;
  citizen: CitizenSummary | null;
  citizens: CitizenSummary[];
}

export interface HealthResponse {
  status: string;
  db: string;
  store_mode: string;
  ai_provider: string;
  is_generative?: boolean;
  storage_mode: string;
  demo_mode: boolean;
}

export interface AIStatusResponse {
  is_generative: boolean;
  provider_kind: "gemini" | "ollama" | "local_fallback" | string;
  provider_name: string;
  model?: string;
  can_configure_in_ui?: boolean;
}

export interface ProvenanceEntry {
  source: string;
  source_doc_id?: string;
  confidence: number;
  verified: boolean;
}

export interface ValidationWarning {
  code: string;
  severity: "LOW" | "MEDIUM" | "HIGH";
  message_en: string;
  message_hi: string;
  related_docs?: string[];
}

export interface CitizenSummary {
  id: string;
  managed_by_user_id: string;
  full_name: string;
  phone?: string;
  state_code: string;
  district?: string;
  preferred_lang: string;
  profile_data: Record<string, unknown>;
  profile_provenance: Record<string, ProvenanceEntry>;
  consent_given: boolean;
  document_count: number;
  verified_doc_count: number;
  uploaded_doc_types: string[];
  validation_warnings: ValidationWarning[];
  highest_risk_severity: "LOW" | "MEDIUM" | "HIGH";
}

export interface CitizenDocument {
  id: string;
  citizen_id: string;
  doc_type: string;
  original_filename: string;
  mime_type: string;
  storage_path: string;
  ocr_status: string;
  image_quality: string;
  extracted_data: Record<string, unknown>;
  field_confidences: Record<string, number>;
  validation_warnings: ValidationWarning[];
  is_verified_by_user: boolean;
  issued_at?: string;
  expires_at?: string;
  created_at: string;
}

export interface FormFieldSpec {
  key: string;
  label_en: string;
  label_hi: string;
  type: string;
  required: boolean;
}

export interface Scheme {
  id: string;
  slug: string;
  name_en: string;
  name_hi: string;
  ministry: string;
  level: string;
  state_code: string;
  category: string;
  benefit_summary_en: string;
  benefit_summary_hi: string;
  required_docs: string[];
  source_url?: string;
  form_schema?: FormFieldSpec[];
}

export interface SchemeChunk {
  id: string;
  scheme_slug: string;
  scheme_name_en: string;
  scheme_name_hi: string;
  chunk_index: number;
  section_title: string;
  content: string;
  similarity?: number;
}

export interface Citation {
  chunk_id: string;
  scheme_slug: string;
  section: string;
  snippet: string;
  similarity: number;
}

export interface LanguageSpec {
  code: string;
  name_en: string;
  native_name: string;
  speech_locale: string;
  sample_prompt: string;
}

export interface DocumentLineupItem {
  doc_type: string;
  label_en: string;
  label_hi: string;
  category: string;
  requirement_note_en: string;
  requirement_note_hi: string;
  applicable_schemes: string[];
  is_optional_by_default: boolean;
  status: "missing" | "pending_verify" | "verified";
  document?: CitizenDocument;
}

export interface MissingDocumentPrompt {
  doc_type: string;
  label_en: string;
  label_hi: string;
  label_localized: string;
  scheme_slug: string;
  required: boolean;
  reason_en: string;
  reason_localized: string;
}

export interface FollowUpQuestion {
  field_key: string;
  question_hi: string;
  question_en: string;
  question_localized?: string;
  answer_type: string;
}

export interface MatchedSchemeResult {
  slug: string;
  name_en: string;
  name_hi: string;
  verdict: string;
  benefit_summary_en: string;
  benefit_summary_hi: string;
  satisfied_docs_from_vault: string[];
  missing_docs: string[];
  citations: Citation[];
}

export interface RejectionRisk {
  code: string;
  severity: "LOW" | "MEDIUM" | "HIGH";
  field?: string;
  message_en: string;
  message_hi: string;
}

export interface Application {
  id: string;
  citizen_id: string;
  scheme_id: string;
  scheme_slug: string;
  scheme_name_en?: string;
  scheme_name_hi?: string;
  form_data: Record<string, unknown>;
  field_provenance: Record<string, ProvenanceEntry>;
  missing_required_fields: string[];
  rejection_risks: RejectionRisk[];
  risk_level: "LOW" | "MEDIUM" | "HIGH";
  status: "draft" | "ready" | "submitted" | "rejected";
  submission_mode?: string;
  disclaimer?: string;
  tracking_ref?: string;
  portal_state:
    | "DRAFT"
    | "READY_TO_APPLY"
    | "PORTAL_OPENED"
    | "AWAITING_USER_ACTION"
    | "READY_FOR_FINAL_REVIEW"
    | "SUBMITTED"
    | "PENDING_VERIFICATION"
    | "APPROVED"
    | "REJECTED"
    | "FAILED"
    | string;
  external_ref?: string;
  portal_name?: string;
  submission_evidence?: Record<string, unknown>;
  status_verification_source?: string;
  portal_submitted_at?: string;
  portal_last_error?: string;
  submitted_at?: string;
  updated_at: string;
}

export interface PortalFieldMapping {
  internal_field: string;
  portal_label_hints: string[];
  verified_dom_selectors: string[];
  input_type: string;
  sensitive_mask?: boolean;
  depends_on?: string;
  human_gate?: string;
  portal_step: string;
  notes?: string;
}

export interface PortalRegistryEntry {
  scheme_id: string;
  scheme_name_en: string;
  official_portal_url: string;
  application_url: string;
  integration_method: "official_api" | "browser_assisted" | "guided_handoff" | string;
  required_fields: string[];
  optional_fields: string[];
  field_mappings: PortalFieldMapping[];
  document_requirements: string[];
  authentication_requirements: string[];
  human_intervention_steps: string[];
  submission_verification_method: string;
  integration_status: "verified" | "partial_unverified_dom" | "guided_only" | string;
  live_dom_verified: boolean;
  last_verified_at: string;
  terms_summary: string;
}

export interface PortalSessionPlan {
  application_id: string;
  scheme_slug: string;
  integration_method: string;
  integration_status: string;
  live_dom_verified: boolean;
  official_portal_url: string;
  application_url: string;
  portal_state: string;
  validation: {
    ready: boolean;
    missing_fields: string[];
    invalid_fields: string[];
    dependency_warnings: string[];
    high_risk_blockers: string[];
  };
  populated_fields: Array<{
    internal_field: string;
    value?: unknown;
    portal_label_hints: string[];
    verified_dom_selectors: string[];
    input_type: string;
    depends_on?: string;
    human_gate?: string;
    portal_step: string;
  }>;
  human_required_gates: string[];
  human_intervention_steps: string[];
  privacy_notice: string;
  final_review_required: boolean;
}

export interface VoiceTurnResponse {
  conversation_id: string;
  transcribed_text?: string;
  language: string;
  language_label?: string;
  intent: string;
  reply_localized: string;
  reply_hi: string;
  reply_en: string;
  speech_text: string;
  matched_schemes: MatchedSchemeResult[];
  follow_up_questions: FollowUpQuestion[];
  missing_document_prompts: MissingDocumentPrompt[];
  application_draft: Application | null;
}

export interface CSCDashboardResponse {
  kpis: {
    total_citizens: number;
    total_documents: number;
    ready_applications: number;
    submitted_applications: number;
    high_risk_alerts_caught: number;
    avg_seconds_saved_per_app: number;
  };
  citizen_queue: Array<{
    citizen_id: string;
    full_name: string;
    state_code: string;
    district: string;
    document_count: number;
    verified_doc_count: number;
    uploaded_doc_types: string[];
    eligible_schemes: string[];
    risk_level: "LOW" | "MEDIUM" | "HIGH";
    warnings: ValidationWarning[];
    ready_applications: number;
    submitted_applications: number;
  }>;
}
