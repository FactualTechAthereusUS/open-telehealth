DROP INDEX IF EXISTS idx_cases_assigned_physician_id;
ALTER TABLE cases
    DROP COLUMN assigned_physician_id,
    DROP COLUMN claimed_at;
