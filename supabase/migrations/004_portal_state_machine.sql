-- ============================================================================
-- JanSahayak Official Portal State Machine & Submission Evidence (004)
-- Strictly separates internal app ID / local PDF packet ref from official
-- government portal status and external acknowledgement numbers.
-- ============================================================================

ALTER TABLE applications
    ADD COLUMN IF NOT EXISTS portal_state TEXT NOT NULL DEFAULT 'DRAFT'
        CHECK (portal_state IN (
            'DRAFT',
            'READY_TO_APPLY',
            'PORTAL_OPENED',
            'AWAITING_USER_ACTION',
            'READY_FOR_FINAL_REVIEW',
            'SUBMITTED',
            'PENDING_VERIFICATION',
            'APPROVED',
            'REJECTED',
            'FAILED'
        ));

ALTER TABLE applications
    ADD COLUMN IF NOT EXISTS external_ref TEXT NOT NULL DEFAULT '';

ALTER TABLE applications
    ADD COLUMN IF NOT EXISTS portal_name TEXT NOT NULL DEFAULT '';

ALTER TABLE applications
    ADD COLUMN IF NOT EXISTS submission_evidence JSONB NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE applications
    ADD COLUMN IF NOT EXISTS status_verification_source TEXT NOT NULL DEFAULT '';

ALTER TABLE applications
    ADD COLUMN IF NOT EXISTS portal_submitted_at TIMESTAMPTZ;

ALTER TABLE applications
    ADD COLUMN IF NOT EXISTS portal_last_error TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_applications_portal_state ON applications (citizen_id, portal_state);
CREATE INDEX IF NOT EXISTS idx_applications_external_ref ON applications (external_ref) WHERE external_ref <> '';
