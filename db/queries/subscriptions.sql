-- name: CreateSubscription :one
INSERT INTO subscriptions (
    patient_id, case_id, plan, status, product, amount_cents, doctor_fee_cents,
    stripe_customer_id, stripe_subscription_id, stripe_payment_intent_id,
    stripe_setup_intent_id, priority_review, shipping_protection
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING *;

-- name: GetSubscriptionBySetupIntentID :one
SELECT * FROM subscriptions WHERE stripe_setup_intent_id = $1;

-- SetSubscriptionPaymentMethod records the saved card once the SetupIntent
-- succeeds; the pending guard keeps the webhook idempotent on redelivery.
-- name: SetSubscriptionPaymentMethod :one
UPDATE subscriptions
SET stripe_payment_method_id = $2, card_last4 = $3, card_brand = $4
WHERE stripe_setup_intent_id = $1 AND status = 'pending'
RETURNING *;

-- SetSubscriptionCardByStripeSubID records the saved card + payment method on a
-- subscription once invoice.paid confirms the checkout charge. Keyed by the Stripe
-- subscription id (set at checkout). Display-only + best-effort — no status guard so
-- it works after the row has already flipped active in the same webhook.
-- name: SetSubscriptionCardByStripeSubID :one
UPDATE subscriptions
SET stripe_payment_method_id = $2, card_last4 = $3, card_brand = $4
WHERE stripe_subscription_id = $1
RETURNING *;

-- SetSubscriptionCharged attaches the Stripe subscription + payment intent created
-- by the approval charge to the existing pending row.
-- name: SetSubscriptionCharged :one
UPDATE subscriptions
SET stripe_subscription_id = $2, stripe_payment_intent_id = $3
WHERE id = $1
RETURNING *;

-- name: GetSubscriptionByPatientID :one
SELECT * FROM subscriptions WHERE patient_id = $1 ORDER BY created_at DESC LIMIT 1;

-- name: GetSubscriptionByStripeSubID :one
SELECT * FROM subscriptions WHERE stripe_subscription_id = $1;

-- name: GetSubscriptionByCaseID :one
SELECT * FROM subscriptions WHERE case_id = $1 ORDER BY created_at DESC LIMIT 1;

-- MarkSubscriptionActiveByStripeSubID flips a first-invoice subscription from
-- pending to active. The WHERE status = 'pending' guard makes the webhook
-- idempotent (a redelivered invoice.paid, or a renewal, matches no row).
-- name: MarkSubscriptionActiveByStripeSubID :one
UPDATE subscriptions
SET status = 'active', current_period_end = $2
WHERE stripe_subscription_id = $1 AND status = 'pending'
RETURNING *;

-- name: MarkSubscriptionRefunded :one
UPDATE subscriptions
SET status = 'refunded', refunded_at = NOW(), refund_amount_cents = $2
WHERE id = $1
RETURNING *;

-- name: ListSubscriptionsAdmin :many
SELECT
    s.id, s.patient_id, s.case_id, s.plan, s.status,
    s.started_at, s.current_period_end, s.stripe_subscription_id,
    s.created_at, s.updated_at,
    p.first_name, p.last_name, p.email
FROM subscriptions s
JOIN patients p ON p.id = s.patient_id
ORDER BY s.created_at DESC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: CountSubscriptionsAdmin :one
SELECT
    COUNT(*) AS total,
    COUNT(*) FILTER (WHERE status = 'active') AS active,
    COUNT(*) FILTER (WHERE status = 'past_due') AS past_due
FROM subscriptions;

-- name: MarkSubscriptionPastDueByStripeSubID :one
UPDATE subscriptions
SET status = 'past_due'
WHERE stripe_subscription_id = $1 AND status IN ('active', 'past_due')
RETURNING *;

-- name: MarkSubscriptionCanceledByStripeSubID :one
UPDATE subscriptions
SET status = 'canceled'
WHERE stripe_subscription_id = $1 AND status <> 'refunded'
RETURNING *;
