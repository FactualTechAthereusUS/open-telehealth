-- Assessment-first draft flow: a case + intake are created when a visitor starts
-- the assessment (anonymous, resolved by an HTTP-only cookie) and PATCHed on each
-- step, before any patient account exists. This relaxes the "a case/intake always
-- has a patient" invariant for DRAFT rows only. Anthropometrics and product/plan/
-- state stay NOT NULL (kept with defaults so their generated Go types don't change)
-- and are filled with real values at submit; the flag engine still runs against a
-- complete intake at submit, never against a partial draft.

-- --- cases -------------------------------------------------------------------
-- A draft has no patient yet; provisional product/plan/state until submit+checkout.
ALTER TABLE cases ALTER COLUMN patient_id DROP NOT NULL;
ALTER TABLE cases ALTER COLUMN product SET DEFAULT 'sema_injectable';
ALTER TABLE cases ALTER COLUMN plan SET DEFAULT 'monthly';
ALTER TABLE cases ALTER COLUMN assigned_state SET DEFAULT '';

-- Two new pre-review statuses ahead of the existing physician lifecycle.
ALTER TABLE cases DROP CONSTRAINT cases_status_check;
ALTER TABLE cases ADD CONSTRAINT cases_status_check CHECK (status IN (
    'draft', 'awaiting_payment',
    'pending', 'awaiting_info', 'awaiting_patient_response',
    'approved', 'rejected', 'completed'
));

ALTER TABLE cases ADD COLUMN current_step INT NOT NULL DEFAULT 1;
ALTER TABLE cases ADD COLUMN treatment_type VARCHAR(30);
ALTER TABLE cases ADD COLUMN draft_session_token TEXT;
ALTER TABLE cases ADD COLUMN draft_expires_at TIMESTAMPTZ;
ALTER TABLE cases ADD CONSTRAINT cases_draft_session_token_unique UNIQUE (draft_session_token);

-- --- intakes -----------------------------------------------------------------
-- A draft intake exists before the patient does; anthropometrics default to 0
-- until promoted at submit.
ALTER TABLE intakes ALTER COLUMN patient_id DROP NOT NULL;
ALTER TABLE intakes ALTER COLUMN height_in SET DEFAULT 0;
ALTER TABLE intakes ALTER COLUMN weight_lb SET DEFAULT 0;
ALTER TABLE intakes ALTER COLUMN bmi SET DEFAULT 0;
