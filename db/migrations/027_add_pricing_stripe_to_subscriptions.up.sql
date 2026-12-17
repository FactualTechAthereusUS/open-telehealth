-- Real subscription/payment fields. The subscription is the plan-level PURCHASE (it spans the
-- initial box + later refill cases), so we snapshot product + amount + doctor_fee here at
-- (stubbed) checkout from plan_prices. Stripe columns stay NULL until the Stripe phase. Status
-- gains 'pending' (created, not yet paid) and 'refunded' (rejected + refunded).
ALTER TABLE subscriptions
    ADD COLUMN product VARCHAR(30),
    ADD COLUMN amount_cents INT,
    ADD COLUMN doctor_fee_cents INT,
    ADD COLUMN stripe_customer_id TEXT,
    ADD COLUMN stripe_payment_intent_id TEXT,
    ADD COLUMN refunded_at TIMESTAMPTZ,
    ADD COLUMN refund_amount_cents INT;

ALTER TABLE subscriptions
    ADD CONSTRAINT subscriptions_product_check
        CHECK (product IS NULL OR product IN ('sema_injectable', 'tirz_injectable'));

ALTER TABLE subscriptions DROP CONSTRAINT subscriptions_status_check;
ALTER TABLE subscriptions
    ADD CONSTRAINT subscriptions_status_check
        CHECK (status IN ('pending', 'active', 'paused', 'canceled', 'past_due', 'refunded'));
