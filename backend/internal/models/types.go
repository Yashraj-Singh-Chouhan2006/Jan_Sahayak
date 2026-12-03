package models

import "time"

// UserClaims represents the authenticated caller extracted from Supabase JWT or Demo auth.
type UserClaims struct {
	UserID string `json:"user_id"`
	Role   string `json:"role"` // "citizen" | "csc_operator" | "admin"
	Email  string `json:"email,omitempty"`
	Phone  string `json:"phone,omitempty"`
}

// ProvenanceEntry tracks which document or conversation turn populated a field.
type ProvenanceEntry struct {
	Source      string  `json:"source"`
	SourceDocID string  `json:"source_doc_id,omitempty"`
	Confidence  float64 `json:"confidence"`
	Verified    bool    `json:"verified"`
}

// Citizen represents a beneficiary profile and persistent Document Vault owner.
type Citizen struct {
	ID                string                     `json:"id"`
	ManagedByUserID   string                     `json:"managed_by_user_id"`
	FullName          string                     `json:"full_name"`
	Phone             string                     `json:"phone,omitempty"`
	StateCode         string                     `json:"state_code"`
	District          string                     `json:"district,omitempty"`
	PreferredLang     string                     `json:"preferred_lang"`
	ProfileData       map[string]any             `json:"profile_data"`
	ProfileProvenance map[string]ProvenanceEntry `json:"profile_provenance"`
	ConsentGiven      bool                       `json:"consent_given"`
	ConsentAt         *time.Time                 `json:"consent_at,omitempty"`
	CreatedAt         time.Time                  `json:"created_at"`
	UpdatedAt         time.Time                  `json:"updated_at"`
}

// CitizenSummary wraps a citizen with live vault completeness and risk metadata.
type CitizenSummary struct {
	Citizen
	DocumentCount       int                 `json:"document_count"`
	VerifiedDocCount    int                 `json:"verified_doc_count"`
	UploadedDocTypes    []string            `json:"uploaded_doc_types"`
	ValidationWarnings  []ValidationWarning `json:"validation_warnings"`
	HighestRiskSeverity string              `json:"highest_risk_severity"`
}

// ValidationWarning flags OCR quality, expiry, or cross-document mismatches.
type ValidationWarning struct {
	Code        string   `json:"code"`
	Severity    string   `json:"severity"` // "LOW" | "MEDIUM" | "HIGH"
	MessageEn   string   `json:"message_en"`
	MessageHi   string   `json:"message_hi"`
	RelatedDocs []string `json:"related_docs,omitempty"`
}

// CitizenDocument represents a pre-uploaded document stored in the Document Vault.
type CitizenDocument struct {
	ID                 string              `json:"id"`
	CitizenID          string              `json:"citizen_id"`
	DocType            string              `json:"doc_type"`
	OriginalFilename   string              `json:"original_filename"`
	MimeType           string              `json:"mime_type"`
	StoragePath        string              `json:"storage_path"`
	OCRStatus          string              `json:"ocr_status"`
	ImageQuality       string              `json:"image_quality"`
	ExtractedData      map[string]any      `json:"extracted_data"`
	FieldConfidences   map[string]float64  `json:"field_confidences"`
	ValidationWarnings []ValidationWarning `json:"validation_warnings"`
	IsVerifiedByUser   bool                `json:"is_verified_by_user"`
	IssuedAt           string              `json:"issued_at,omitempty"`
	ExpiresAt          string              `json:"expires_at,omitempty"`
	CreatedAt          time.Time           `json:"created_at"`
	UpdatedAt          time.Time           `json:"updated_at"`
}

// FormFieldSpec defines one field in a government scheme's official application schema.
type FormFieldSpec struct {
	Key        string   `json:"key"`
	LabelEn    string   `json:"label_en"`
	LabelHi    string   `json:"label_hi"`
	Type       string   `json:"type"` // "string" | "number" | "boolean" | "date"
	Required   bool     `json:"required"`
	VaultPaths []string `json:"vault_paths,omitempty"` // Candidate keys in profile_data / documents
}

// Scheme represents an official government welfare scheme in the catalog.
type Scheme struct {
	ID               string          `json:"id"`
	Slug             string          `json:"slug"`
	NameEn           string          `json:"name_en"`
	NameHi           string          `json:"name_hi"`
	Ministry         string          `json:"ministry"`
	Level            string          `json:"level"` // "central" | "state"
	StateCode        string          `json:"state_code"`
	Category         string          `json:"category"`
	BenefitSummaryEn string          `json:"benefit_summary_en"`
	BenefitSummaryHi string          `json:"benefit_summary_hi"`
	RequiredDocs     []string        `json:"required_docs"`
	FormSchema       []FormFieldSpec `json:"form_schema"`
	EligibilityRules map[string]any  `json:"eligibility_rules"`
	SourceURL        string          `json:"source_url,omitempty"`
	IsActive         bool            `json:"is_active"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

// SchemeChunk represents an indexed section chunk for RAG similarity retrieval.
type SchemeChunk struct {
	ID           string         `json:"id"`
	SchemeID     string         `json:"scheme_id"`
	SchemeSlug   string         `json:"scheme_slug"`
	SchemeNameEn string         `json:"scheme_name_en"`
	SchemeNameHi string         `json:"scheme_name_hi"`
	ChunkIndex   int            `json:"chunk_index"`
	SectionTitle string         `json:"section_title"`
	Content      string         `json:"content"`
	Metadata     map[string]any `json:"metadata"`
	Embedding    []float32      `json:"-"`
	Similarity   float64        `json:"similarity,omitempty"`
}

// Conversation tracks a multi-turn eligibility & autofill voice session.
type Conversation struct {
	ID                string         `json:"id"`
	CitizenID         string         `json:"citizen_id"`
	InitiatedByUserID string         `json:"initiated_by_user_id"`
	ActiveSchemeSlug  string         `json:"active_scheme_slug,omitempty"`
	CollectedAnswers  map[string]any `json:"collected_answers"`
	Status            string         `json:"status"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
}

// ConversationTurn logs a single user or assistant turn.
type ConversationTurn struct {
	ID                string         `json:"id"`
	ConversationID    string         `json:"conversation_id"`
	Role              string         `json:"role"` // "user" | "assistant"
	Transcript        string         `json:"transcript"`
	Language          string         `json:"language"`
	StructuredOutput  map[string]any `json:"structured_output,omitempty"`
	RetrievedChunkIDs []string       `json:"retrieved_chunk_ids,omitempty"`
	CreatedAt         time.Time      `json:"created_at"`
}

// VoiceTurnRequest is the frozen payload for POST /api/v1/voice/turn.
type VoiceTurnRequest struct {
	CitizenID      string         `json:"citizen_id"`
	ConversationID string         `json:"conversation_id,omitempty"`
	Transcript     string         `json:"transcript"`
	Language       string         `json:"language"`
	Answers        map[string]any `json:"answers,omitempty"`
}

// Citation points to a retrieved official guideline chunk.
type Citation struct {
	ChunkID    string  `json:"chunk_id"`
	SchemeSlug string  `json:"scheme_slug"`
	Section    string  `json:"section"`
	Snippet    string  `json:"snippet"`
	Similarity float64 `json:"similarity"`
}

// LanguageSpec describes a supported vernacular voice/chat language.
type LanguageSpec struct {
	Code         string `json:"code"`
	NameEn       string `json:"name_en"`
	NativeName   string `json:"native_name"`
	SpeechLocale string `json:"speech_locale"`
	SamplePrompt string `json:"sample_prompt"`
}

// DocumentLineupItem represents one slot in the citizen's optional/required Document Vault lineup.
type DocumentLineupItem struct {
	DocType             string           `json:"doc_type"`
	LabelEn             string           `json:"label_en"`
	LabelHi             string           `json:"label_hi"`
	Category            string           `json:"category"` // "core_identity" | "household_eligibility" | "optional_supporting"
	RequirementNoteEn   string           `json:"requirement_note_en"`
	RequirementNoteHi   string           `json:"requirement_note_hi"`
	ApplicableSchemes   []string         `json:"applicable_schemes"`
	IsOptionalByDefault bool             `json:"is_optional_by_default"`
	Status              string           `json:"status"` // "missing" | "pending_verify" | "verified"
	Document            *CitizenDocument `json:"document,omitempty"`
}

// MissingDocumentPrompt tells the citizen/frontend which required document for a target
// scheme is not yet in the Document Vault and offers an immediate upload prompt.
type MissingDocumentPrompt struct {
	DocType         string `json:"doc_type"`
	LabelEn         string `json:"label_en"`
	LabelHi         string `json:"label_hi"`
	LabelLocalized  string `json:"label_localized"`
	SchemeSlug      string `json:"scheme_slug"`
	Required        bool   `json:"required"`
	ReasonEn        string `json:"reason_en"`
	ReasonLocalized string `json:"reason_localized"`
}

// FollowUpQuestion represents a concise vernacular clarification question.
type FollowUpQuestion struct {
	FieldKey          string `json:"field_key"`
	QuestionHi        string `json:"question_hi"`
	QuestionEn        string `json:"question_en"`
	QuestionLocalized string `json:"question_localized,omitempty"`
	AnswerType        string `json:"answer_type"` // "boolean" | "string" | "number"
}

// MatchedSchemeResult summarizes eligibility + vault readiness for a matched scheme.
type MatchedSchemeResult struct {
	Slug                   string     `json:"slug"`
	NameEn                 string     `json:"name_en"`
	NameHi                 string     `json:"name_hi"`
	Verdict                string     `json:"verdict"` // "ELIGIBLE" | "CONDITIONALLY_ELIGIBLE" | "INELIGIBLE" | "NEEDS_INFO"
	BenefitSummaryEn       string     `json:"benefit_summary_en"`
	BenefitSummaryHi       string     `json:"benefit_summary_hi"`
	SatisfiedDocsFromVault []string   `json:"satisfied_docs_from_vault"`
	MissingDocs            []string   `json:"missing_docs"`
	Citations              []Citation `json:"citations"`
}

// VoiceTurnResponse is the frozen response contract for /voice/turn and /voice/turn-audio.
type VoiceTurnResponse struct {
	ConversationID         string                  `json:"conversation_id"`
	TranscribedText        string                  `json:"transcribed_text,omitempty"`
	Language               string                  `json:"language"`
	LanguageLabel          string                  `json:"language_label,omitempty"`
	Intent                 string                  `json:"intent"`
	ReplyLocalized         string                  `json:"reply_localized"`
	ReplyHi                string                  `json:"reply_hi"`
	ReplyEn                string                  `json:"reply_en"`
	SpeechText             string                  `json:"speech_text"`
	MatchedSchemes         []MatchedSchemeResult   `json:"matched_schemes"`
	FollowUpQuestions      []FollowUpQuestion      `json:"follow_up_questions"`
	MissingDocumentPrompts []MissingDocumentPrompt `json:"missing_document_prompts"`
	ApplicationDraft       *Application            `json:"application_draft"`
}

// RejectionRisk represents a pre-submission validation issue caught before portal submission.
type RejectionRisk struct {
	Code      string `json:"code"`
	Severity  string `json:"severity"` // "LOW" | "MEDIUM" | "HIGH"
	Field     string `json:"field,omitempty"`
	MessageEn string `json:"message_en"`
	MessageHi string `json:"message_hi"`
}

// Application represents an auto-filled scheme application draft or submitted packet.
type Application struct {
	ID                    string                     `json:"id"`
	CitizenID             string                     `json:"citizen_id"`
	SchemeID              string                     `json:"scheme_id"`
	SchemeSlug            string                     `json:"scheme_slug"`
	SchemeNameEn          string                     `json:"scheme_name_en,omitempty"`
	SchemeNameHi          string                     `json:"scheme_name_hi,omitempty"`
	ConversationID        string                     `json:"conversation_id,omitempty"`
	CreatedByUserID       string                     `json:"created_by_user_id"`
	FormData              map[string]any             `json:"form_data"`
	FieldProvenance       map[string]ProvenanceEntry `json:"field_provenance"`
	MissingRequiredFields []string                   `json:"missing_required_fields"`
	RejectionRisks        []RejectionRisk            `json:"rejection_risks"`
	RiskLevel             string                     `json:"risk_level"` // "LOW" | "MEDIUM" | "HIGH"
	Status                   string                     `json:"status"`     // "draft" | "ready" | "submitted" | "rejected"
	SubmissionMode           string                     `json:"submission_mode,omitempty"` // "local_packet_prepared"
	Disclaimer               string                     `json:"disclaimer,omitempty"`
	TrackingRef              string                     `json:"tracking_ref,omitempty"`
	PortalState              string                     `json:"portal_state"`
	ExternalRef              string                     `json:"external_ref,omitempty"`
	PortalName               string                     `json:"portal_name,omitempty"`
	SubmissionEvidence       map[string]any             `json:"submission_evidence,omitempty"`
	StatusVerificationSource string                     `json:"status_verification_source,omitempty"`
	PortalSubmittedAt        *time.Time                 `json:"portal_submitted_at,omitempty"`
	PortalLastError          string                     `json:"portal_last_error,omitempty"`
	SubmittedAt              *time.Time                 `json:"submitted_at,omitempty"`
	CreatedAt             time.Time                  `json:"created_at"`
	UpdatedAt             time.Time                  `json:"updated_at"`
}

// CSCCitizenQueueItem summarizes one citizen row in the CSC Batch Operator Dashboard.
type CSCCitizenQueueItem struct {
	CitizenID         string              `json:"citizen_id"`
	FullName          string              `json:"full_name"`
	StateCode         string              `json:"state_code"`
	District          string              `json:"district"`
	DocumentCount     int                 `json:"document_count"`
	VerifiedDocCount  int                 `json:"verified_doc_count"`
	UploadedDocTypes  []string            `json:"uploaded_doc_types"`
	EligibleSchemes   []string            `json:"eligible_schemes"`
	RiskLevel         string              `json:"risk_level"`
	Warnings          []ValidationWarning `json:"warnings"`
	ReadyApplications int                 `json:"ready_applications"`
	SubmittedApps     int                 `json:"submitted_applications"`
}

// CSCDashboardKPIs holds aggregate operator throughput and risk stats.
type CSCDashboardKPIs struct {
	TotalCitizens         int `json:"total_citizens"`
	TotalDocuments        int `json:"total_documents"`
	ReadyApplications     int `json:"ready_applications"`
	SubmittedApplications int `json:"submitted_applications"`
	HighRiskAlertsCaught  int `json:"high_risk_alerts_caught"`
	AvgSecondsSavedPerApp int `json:"avg_seconds_saved_per_app"`
}

// CSCDashboardResponse is returned by GET /api/v1/csc/dashboard.
type CSCDashboardResponse struct {
	KPIs         CSCDashboardKPIs      `json:"kpis"`
	CitizenQueue []CSCCitizenQueueItem `json:"citizen_queue"`
}

// BatchUploadItemResult reports the status of one file in a concurrent CSC batch upload.
type BatchUploadItemResult struct {
	Filename string           `json:"filename"`
	Success  bool             `json:"success"`
	Document *CitizenDocument `json:"document,omitempty"`
	Error    string           `json:"error,omitempty"`
}
