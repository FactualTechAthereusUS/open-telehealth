-- Server-owned price list: the source of truth for what we charge per (product, plan).
-- Flat per-plan price (not a function of dose). Prices seeded from docs/pricing-routing.md.
-- doctor_fee_cents = the non-refundable consult fee retained when a physician REJECTS (used
-- later at refund time). Placeholder = $30 (the "the prescriber group at $30" cost) — CONFIRM before Stripe.
CREATE TABLE plan_prices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product VARCHAR(30) NOT NULL,
    plan VARCHAR(20) NOT NULL,
    cycle_months INT NOT NULL,
    price_cents INT NOT NULL,
    -- Monthly plans bill a promo first month then a higher recurring price; multi-month plans are
    -- a single upfront total (renewal_price_cents stays NULL). Recurring billing is a later phase.
    renewal_price_cents INT,
    doctor_fee_cents INT NOT NULL DEFAULT 0,
    active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT plan_prices_product_check CHECK (product IN ('sema_injectable', 'tirz_injectable')),
    CONSTRAINT plan_prices_plan_check CHECK (plan IN ('monthly', 'three_month', 'six_month', 'twelve_month')),
    CONSTRAINT plan_prices_product_plan_unique UNIQUE (product, plan)
);

INSERT INTO plan_prices (product, plan, cycle_months, price_cents, renewal_price_cents, doctor_fee_cents) VALUES
    ('sema_injectable', 'monthly',       1,  24900, 29900, 3000),
    ('sema_injectable', 'three_month',   3,  71100,  NULL, 3000),
    ('sema_injectable', 'six_month',     6, 142200,  NULL, 3000),
    ('sema_injectable', 'twelve_month', 12, 238800,  NULL, 3000),
    ('tirz_injectable', 'monthly',       1,  29900, 39900, 3000),
    ('tirz_injectable', 'three_month',   3, 101700,  NULL, 3000),
    ('tirz_injectable', 'six_month',     6, 179400,  NULL, 3000),
    ('tirz_injectable', 'twelve_month', 12, 339600,  NULL, 3000);

CREATE TRIGGER trigger_plan_prices_updated_at
    BEFORE UPDATE ON plan_prices
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
