-- Display-safe card metadata (last4 + brand) for the saved payment method, so the
-- patient portal can show "Visa ending 4242" without a Stripe round-trip. Populated
-- from the PaymentMethod at setup_intent.succeeded. Not PCI-sensitive (never the full PAN).
ALTER TABLE subscriptions
    ADD COLUMN card_last4 TEXT,
    ADD COLUMN card_brand TEXT;
