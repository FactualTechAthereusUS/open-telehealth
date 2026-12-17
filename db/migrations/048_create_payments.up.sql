-- Payment history: one row per paid Stripe invoice, written by the invoice.paid
-- webhook. Drives the patient portal's billing history. stripe_invoice_id is
-- UNIQUE so a Stripe redelivery is an idempotent no-op (ON CONFLICT DO NOTHING).
CREATE TABLE payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stripe_invoice_id TEXT NOT NULL UNIQUE,
    patient_id UUID NOT NULL REFERENCES patients(id),
    subscription_id UUID NOT NULL REFERENCES subscriptions(id),
    -- amount_paid from the invoice payload: the real charged total including
    -- one-time addons — NOT the recurring plan price.
    amount_cents INTEGER NOT NULL,
    hosted_invoice_url TEXT,
    paid_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_payments_patient_paid_at ON payments(patient_id, paid_at DESC);
