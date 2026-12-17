ALTER TABLE cases ADD COLUMN current_step INT NOT NULL DEFAULT 1;
ALTER TABLE cases ADD COLUMN treatment_type VARCHAR(30);
ALTER TABLE cases ADD COLUMN draft_session_token TEXT;
ALTER TABLE cases ADD COLUMN draft_expires_at TIMESTAMPTZ;
ALTER TABLE cases ADD CONSTRAINT cases_draft_session_token_unique UNIQUE (draft_session_token);
