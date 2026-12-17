-- Inbound webhook auth: the static bearer token each pharmacy presents when it
-- POSTs order-status events to our receiver (pharmacy -> us). The token is a
-- shared secret we generate and hand to the pharmacy; we store only its SHA-256
-- hash (hex) and compare the hash of the presented token, so a DB leak never
-- exposes a usable credential. High-entropy random tokens use a fast hash
-- (SHA-256), not bcrypt.
--
-- One active token per (pharmacy, environment). Rotation = revoke the old row
-- and insert a new active one; the raw token is unrecoverable from here (kept
-- only in the secrets vault at generation time).

CREATE TABLE pharmacy_webhook_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pharmacy_id UUID NOT NULL REFERENCES pharmacies(id) ON DELETE CASCADE,
    environment VARCHAR(20) NOT NULL,
    token_hash VARCHAR(64) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    rotated_at TIMESTAMPTZ,

    CONSTRAINT pharmacy_webhook_tokens_environment_check CHECK (environment IN ('staging', 'production')),
    CONSTRAINT pharmacy_webhook_tokens_status_check CHECK (status IN ('active', 'revoked'))
);

-- At most one active token per pharmacy+environment; revoked rows are unconstrained
-- so rotation history is retained.
CREATE UNIQUE INDEX idx_pharmacy_webhook_tokens_active
    ON pharmacy_webhook_tokens (pharmacy_id, environment)
    WHERE status = 'active';

CREATE TRIGGER trigger_pharmacy_webhook_tokens_updated_at
    BEFORE UPDATE ON pharmacy_webhook_tokens
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- Seed: Partner Pharmacy C (partner_c_api), STAGING only. The value stored is
-- SHA-256(raw token) — the raw token lives in a secrets manager, never here. This seed value is a PUBLIC placeholder — rotate it before accepting real webhooks.
-- LifeFile / Partner B and all production tokens are added when issued.
INSERT INTO pharmacy_webhook_tokens (pharmacy_id, environment, token_hash)
SELECT p.id, 'staging', '0f8f538407469ac8b56efe82f35ff0d3c5a28fa04ad869aeec0aa8136c0c753a'
FROM pharmacies p
WHERE p.code = 'partner_c';
