-- The server-side draft flow is retired: the intake is collected client-side and
-- sent once at submit. These columns (added in 019) are now unused.
ALTER TABLE cases DROP COLUMN IF EXISTS draft_session_token;
ALTER TABLE cases DROP COLUMN IF EXISTS draft_expires_at;
ALTER TABLE cases DROP COLUMN IF EXISTS current_step;
ALTER TABLE cases DROP COLUMN IF EXISTS treatment_type;
