export type DemoRole = "citizen" | "csc_operator";

export interface HealthResponse {
  status: string;
  db: string;
  store_mode: string;
  ai_provider: string;
  storage_mode: string;
  demo_mode: boolean;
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
  form_schema?: Array<{
    key: string;
    label_en: string;
    label_hi: string;
    type: string;
    required: boolean;
  }>;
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
  tracking_ref?: string;
  submitted_at?: string;
  updated_at: string;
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
