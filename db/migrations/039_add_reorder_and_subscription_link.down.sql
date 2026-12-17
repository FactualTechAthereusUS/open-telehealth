DROP INDEX IF EXISTS idx_cases_stripe_invoice_id;
DROP INDEX IF EXISTS idx_cases_subscription_id;
ALTER TABLE cases DROP COLUMN IF EXISTS stripe_invoice_id;
ALTER TABLE cases DROP COLUMN IF EXISTS box_sequence;
ALTER TABLE cases DROP COLUMN IF EXISTS subscription_id;

ALTER TABLE cases DROP CONSTRAINT cases_type_check;
UPDATE cases SET type = 'refill' WHERE type = 'reorder';
ALTER TABLE cases ADD CONSTRAINT cases_type_check CHECK (type IN ('new', 'refill'));
