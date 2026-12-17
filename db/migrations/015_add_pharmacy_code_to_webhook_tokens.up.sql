-- Denormalize the pharmacy code onto the webhook-token row so the owning
-- pharmacy is readable at a glance (e.g. 'partner_c') without joining pharmacies.
-- The code matches domain.Pharmacy and the webhook URL path. Added nullable,
-- backfilled from the FK, then set NOT NULL — safe against the rows already present.

ALTER TABLE pharmacy_webhook_tokens
    ADD COLUMN pharmacy_code VARCHAR(30);

UPDATE pharmacy_webhook_tokens t
SET pharmacy_code = p.code
FROM pharmacies p
WHERE p.id = t.pharmacy_id;

ALTER TABLE pharmacy_webhook_tokens
    ALTER COLUMN pharmacy_code SET NOT NULL;
