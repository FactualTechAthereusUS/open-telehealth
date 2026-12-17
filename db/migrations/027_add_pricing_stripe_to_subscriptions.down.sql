ALTER TABLE subscriptions DROP CONSTRAINT subscriptions_status_check;
ALTER TABLE subscriptions
    ADD CONSTRAINT subscriptions_status_check
        CHECK (status IN ('active', 'paused', 'canceled', 'past_due'));

ALTER TABLE subscriptions DROP CONSTRAINT subscriptions_product_check;

ALTER TABLE subscriptions
    DROP COLUMN product,
    DROP COLUMN amount_cents,
    DROP COLUMN doctor_fee_cents,
    DROP COLUMN stripe_customer_id,
    DROP COLUMN stripe_payment_intent_id,
    DROP COLUMN refunded_at,
    DROP COLUMN refund_amount_cents;
