-- Rename the follow-on case type 'refill' -> 'reorder'. Every box is a fresh, newly
-- e-signed Rx (LifeFile honors no refills), so "refill" collided with the pharmacy
-- meaning; "reorder" is our internal label for any box after the first. The pharmacy
-- gateway's own rxType field is unrelated and stays "new".
--
-- Also link a case to its subscription (so all boxes of a plan group under one plan),
-- record which box it is (box_sequence: 1, 2, 3...), and the Stripe invoice that
-- triggered a payment-driven reorder (unique, so a redelivered renewal can't spawn a
-- duplicate case).

-- Drop the old constraint BEFORE the data migration: 'reorder' is not yet an allowed
-- value, so the UPDATE would violate the old CHECK if it ran first.
ALTER TABLE cases DROP CONSTRAINT cases_type_check;
UPDATE cases SET type = 'reorder' WHERE type = 'refill';
ALTER TABLE cases ADD CONSTRAINT cases_type_check CHECK (type IN ('new', 'reorder'));

ALTER TABLE cases ADD COLUMN subscription_id UUID REFERENCES subscriptions(id) ON DELETE SET NULL;
ALTER TABLE cases ADD COLUMN box_sequence INT NOT NULL DEFAULT 1;
ALTER TABLE cases ADD COLUMN stripe_invoice_id TEXT;

CREATE INDEX idx_cases_subscription_id ON cases(subscription_id);
-- Partial unique: new cases and prepaid mid-plan boxes carry no invoice (NULL), but a
-- given payment-driven renewal invoice can spawn at most one reorder case.
CREATE UNIQUE INDEX idx_cases_stripe_invoice_id ON cases(stripe_invoice_id) WHERE stripe_invoice_id IS NOT NULL;
