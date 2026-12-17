-- Charge-on-approval: the card is saved at checkout via a Stripe SetupIntent ($0),
-- then charged when a physician approves. Track the SetupIntent + saved payment
-- method, and the one-time add-on opt-ins chosen at checkout (charged on approval).
ALTER TABLE subscriptions
    ADD COLUMN stripe_setup_intent_id TEXT,
    ADD COLUMN stripe_payment_method_id TEXT,
    ADD COLUMN priority_review BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN shipping_protection BOOLEAN NOT NULL DEFAULT FALSE;
