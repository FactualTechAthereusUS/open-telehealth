-- Per-checkout ad-tracking snapshot, keyed by the Stripe payment-intent id. Written
-- at checkout (when the browser can still give us fbc/fbp and we can read IP/UA),
-- so the later invoice.paid webhook — which only knows "pi_… paid" — can look these
-- up and fire the Meta Purchase event. The freshest possible identifiers for THIS
-- payment. No PHI (machine ids only).
CREATE TABLE meta_attribution (
    id                   BIGSERIAL PRIMARY KEY,
    provider             TEXT NOT NULL,                 -- "stripe"
    provider_payment_id  TEXT NOT NULL,                 -- Stripe payment_intent id (pi_…)
    patient_id           UUID REFERENCES patients(id) ON DELETE SET NULL,
    fbc                  TEXT NOT NULL,
    fbp                  TEXT,
    client_ip_address    TEXT,
    client_user_agent    TEXT,
    sent_to_meta         BOOLEAN NOT NULL DEFAULT FALSE,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at              TIMESTAMPTZ,

    CONSTRAINT meta_attribution_provider_payment_unique UNIQUE (provider, provider_payment_id)
);

CREATE INDEX idx_meta_attribution_patient_id ON meta_attribution(patient_id);
