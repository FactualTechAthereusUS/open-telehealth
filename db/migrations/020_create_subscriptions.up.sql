-- Subscriptions: one recurring plan per patient, created at (stubbed) checkout.
-- Real billing (Stripe) is not integrated yet, so current_period_end / card /
-- stripe_subscription_id stay null until then; plan/status/started are real.

CREATE TABLE subscriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    patient_id UUID NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    case_id UUID REFERENCES cases(id) ON DELETE SET NULL,

    plan VARCHAR(20) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active',

    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- Set by the billing provider once Stripe is wired.
    current_period_end TIMESTAMPTZ,
    stripe_subscription_id TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT subscriptions_plan_check CHECK (plan IN ('monthly', 'three_month', 'six_month', 'twelve_month')),
    CONSTRAINT subscriptions_status_check CHECK (status IN ('active', 'paused', 'canceled', 'past_due'))
);

CREATE INDEX idx_subscriptions_patient_id ON subscriptions(patient_id);
CREATE INDEX idx_subscriptions_status ON subscriptions(status);

CREATE TRIGGER trigger_subscriptions_updated_at
    BEFORE UPDATE ON subscriptions
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
