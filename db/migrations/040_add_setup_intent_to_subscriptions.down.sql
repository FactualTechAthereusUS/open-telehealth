ALTER TABLE subscriptions
    DROP COLUMN stripe_setup_intent_id,
    DROP COLUMN stripe_payment_method_id,
    DROP COLUMN priority_review,
    DROP COLUMN shipping_protection;
