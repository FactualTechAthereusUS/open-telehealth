-- Reconcile migration 039's changes on any environment whose schema_migrations
-- counter is ahead of its actual schema (prod had its dirty flag cleared past 039/040
-- without those versions' DDL ever fully applying, so cases.subscription_id and friends
-- went missing while the version read 43). Idempotent — a no-op on a correct schema.
ALTER TABLE cases ADD COLUMN IF NOT EXISTS subscription_id UUID REFERENCES subscriptions(id) ON DELETE SET NULL;
ALTER TABLE cases ADD COLUMN IF NOT EXISTS box_sequence INT NOT NULL DEFAULT 1;
ALTER TABLE cases ADD COLUMN IF NOT EXISTS stripe_invoice_id TEXT;

-- Reorder rename + constraint (idempotent): only migrate data if the legacy value exists.
ALTER TABLE cases DROP CONSTRAINT IF EXISTS cases_type_check;
UPDATE cases SET type = 'reorder' WHERE type = 'refill';
ALTER TABLE cases ADD CONSTRAINT cases_type_check CHECK (type IN ('new', 'reorder'));

CREATE INDEX IF NOT EXISTS idx_cases_subscription_id ON cases(subscription_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_cases_stripe_invoice_id ON cases(stripe_invoice_id) WHERE stripe_invoice_id IS NOT NULL;
