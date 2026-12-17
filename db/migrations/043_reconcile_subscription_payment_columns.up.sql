-- Reconcile the subscriptions + leads schema idempotently.
--
-- Migration 040 uses bare `ADD COLUMN`, which fails (and leaves the DB "dirty") on any
-- environment where `stripe_setup_intent_id` already existed — the atomic ALTER rolls
-- back, so 040/041/042 end up partially applied. This migration re-asserts every column
-- and constraint from 040/041/042 with IF [NOT] EXISTS, so it is safe to run on a DB in
-- any partial state (and a no-op on a fully-migrated one).
ALTER TABLE subscriptions
    ADD COLUMN IF NOT EXISTS stripe_setup_intent_id   TEXT,
    ADD COLUMN IF NOT EXISTS stripe_payment_method_id TEXT,
    ADD COLUMN IF NOT EXISTS priority_review          BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS shipping_protection      BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS card_last4               TEXT,
    ADD COLUMN IF NOT EXISTS card_brand               TEXT;

ALTER TABLE leads DROP CONSTRAINT IF EXISTS leads_status_check;
ALTER TABLE leads ADD CONSTRAINT leads_status_check CHECK (status IN ('open', 'converted', 'disqualified'));
