-- Reverse 018. Re-adding NOT NULL will fail if draft rows still exist — delete
-- them first (DELETE FROM cases WHERE status IN ('draft','awaiting_payment')).

ALTER TABLE intakes ALTER COLUMN bmi DROP DEFAULT;
ALTER TABLE intakes ALTER COLUMN weight_lb DROP DEFAULT;
ALTER TABLE intakes ALTER COLUMN height_in DROP DEFAULT;
ALTER TABLE intakes ALTER COLUMN patient_id SET NOT NULL;

ALTER TABLE cases DROP CONSTRAINT IF EXISTS cases_draft_session_token_unique;
ALTER TABLE cases DROP COLUMN IF EXISTS draft_expires_at;
ALTER TABLE cases DROP COLUMN IF EXISTS draft_session_token;
ALTER TABLE cases DROP COLUMN IF EXISTS treatment_type;
ALTER TABLE cases DROP COLUMN IF EXISTS current_step;

ALTER TABLE cases DROP CONSTRAINT cases_status_check;
ALTER TABLE cases ADD CONSTRAINT cases_status_check CHECK (status IN (
    'pending', 'awaiting_info', 'awaiting_patient_response',
    'approved', 'rejected', 'completed'
));

ALTER TABLE cases ALTER COLUMN assigned_state DROP DEFAULT;
ALTER TABLE cases ALTER COLUMN plan DROP DEFAULT;
ALTER TABLE cases ALTER COLUMN product DROP DEFAULT;
ALTER TABLE cases ALTER COLUMN patient_id SET NOT NULL;
