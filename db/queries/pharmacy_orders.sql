-- name: CreatePharmacyOrder :one
INSERT INTO pharmacy_orders (
    prescription_id, pharmacy_code, reference_id
) VALUES ($1, $2, $3)
RETURNING *;

-- name: GetPharmacyOrderByReferenceID :one
SELECT * FROM pharmacy_orders WHERE reference_id = $1;

-- name: ListPharmacyOrdersByPatientID :many
SELECT po.*, p.molecule, p.strength
FROM pharmacy_orders po
JOIN prescriptions p ON p.id = po.prescription_id
WHERE p.patient_id = $1
ORDER BY po.created_at DESC;

-- name: GetPharmacyOrderByPrescriptionID :one
SELECT * FROM pharmacy_orders WHERE prescription_id = $1;

-- name: ClaimPendingPharmacyOrders :many
-- Outbox claim: atomically grabs up to $1 orders awaiting transmission and stamps
-- claimed_at, so concurrent transmitters (a deploy overlap / scale-out) get
-- disjoint sets and never send the same order twice (FOR UPDATE SKIP LOCKED).
-- Eligible = pending, or failed under the attempt budget (5) — a poisoned order
-- stops after 5 tries and waits for a human — but only if its claim is stale
-- (NULL, or older than the reclaim window). A worker that crashes mid-send leaves
-- a fresh claim that is reclaimed after the window, so an order is never stranded.
-- Oldest first.
UPDATE pharmacy_orders
SET claimed_at = NOW()
WHERE id IN (
    SELECT id FROM pharmacy_orders
    WHERE (transmit_status = 'pending' OR (transmit_status = 'failed' AND transmit_attempts < 5))
      AND (claimed_at IS NULL OR claimed_at < NOW() - INTERVAL '5 minutes')
    ORDER BY created_at ASC
    LIMIT $1
    FOR UPDATE SKIP LOCKED
)
RETURNING *;

-- name: MarkPharmacyOrderSent :one
UPDATE pharmacy_orders
SET transmit_status = 'sent',
    external_order_id = $2,
    raw_request = $3,
    raw_response = $4,
    transmit_attempts = transmit_attempts + 1,
    transmitted_at = NOW(),
    last_error = NULL
WHERE id = $1
RETURNING *;

-- name: MarkPharmacyOrderFailed :one
UPDATE pharmacy_orders
SET transmit_status = 'failed',
    last_error = $2,
    transmit_attempts = transmit_attempts + 1
WHERE id = $1
RETURNING *;

-- name: UpdatePharmacyOrderFulfillment :one
-- From an inbound status webhook, matched on our reference_id. shipped_at is
-- stamped the first time the status reaches 'shipped'.
UPDATE pharmacy_orders
SET fulfillment_status = $2,
    tracking_number = COALESCE($3, tracking_number),
    raw_last_status = $4,
    status_updated_at = NOW(),
    shipped_at = CASE WHEN $2 = 'shipped' AND shipped_at IS NULL THEN NOW() ELSE shipped_at END
WHERE reference_id = $1
RETURNING *;

-- name: ConfirmPharmacyOrderDelivered :one
-- The patient confirming "yes, it arrived" from the portal. Scoped to the owning
-- patient (via the prescription) so one patient can never confirm another's box.
-- Idempotent: delivered_at is only stamped once, and only after the box shipped.
UPDATE pharmacy_orders po
SET delivered_at = COALESCE(po.delivered_at, NOW())
FROM prescriptions p
WHERE po.id = $1
  AND po.prescription_id = p.id
  AND p.patient_id = $2
  AND po.shipped_at IS NOT NULL
RETURNING po.*;

-- name: MarkDeliveryEmailSent :one
-- Claim the right to send the guidance email exactly once. Returns no row if it
-- was already sent, so the confirm endpoint and the fallback job can both call it
-- without ever double-sending.
UPDATE pharmacy_orders
SET delivery_email_sent_at = NOW()
WHERE id = $1 AND delivery_email_sent_at IS NULL
RETURNING *;

-- name: ListPharmacyOrdersAdmin :many
-- Fulfillment rows for one partner, for the admin pharmacy console. This is the
-- transmission projection (our reference id, theirs, the send lifecycle, the
-- error) — deliberately not the customer-facing order list, which carries plan
-- and money instead.
SELECT
    po.id,
    po.reference_id,
    COALESCE(po.external_order_id, '')::text  AS external_order_id,
    po.transmit_status,
    COALESCE(po.fulfillment_status, '')::text AS fulfillment_status,
    COALESCE(po.tracking_number, '')::text    AS tracking_number,
    po.transmit_attempts,
    COALESCE(po.last_error, '')::text         AS last_error,
    po.created_at,
    po.transmitted_at,
    po.shipped_at,
    po.delivered_at,
    rx.molecule,
    rx.strength,
    pt.first_name,
    pt.last_name
FROM pharmacy_orders po
JOIN prescriptions rx ON rx.id = po.prescription_id
JOIN patients pt ON pt.id = rx.patient_id
WHERE po.pharmacy_code = $1
ORDER BY po.created_at DESC
LIMIT $2;

-- name: ListOrdersAwaitingDeliveryEmail :many
-- Fallback for patients who never confirm in the portal: shipped long enough ago
-- that the box has almost certainly arrived, and the guidance email hasn't gone out.
SELECT * FROM pharmacy_orders
WHERE shipped_at IS NOT NULL
  AND shipped_at < NOW() - ($1::int * INTERVAL '1 day')
  AND delivery_email_sent_at IS NULL
ORDER BY shipped_at
LIMIT $2;

-- name: ListOrdersAdmin :many
-- The admin fulfillment roster: one pharmacy order joined to everything an
-- operator needs to act on it — the prescription it ships, the patient and their
-- shipping address, the reviewing physician, and the subscription that paid for it.
--
-- order_state collapses the two independent status columns (transmit_status,
-- fulfillment_status) plus delivered_at into the single state an operator thinks
-- in. The precedence is deliberate: a delivered box is delivered regardless of
-- what the pharmacy last reported, and a transmit failure only surfaces while the
-- pharmacy has told us nothing. These are the raw states the system can actually
-- observe -- no bucket is invented, and nothing reports "in transit" because no
-- pharmacy tells us that.
--
-- Written as a CTE so the state filter and the ORDER BY can reference order_state
-- by name instead of repeating the CASE in three places.
WITH orders AS (
    SELECT
        po.id,
        po.reference_id,
        po.external_order_id,
        po.pharmacy_code,
        po.transmit_status,
        po.fulfillment_status,
        po.tracking_number,
        po.last_error,
        po.transmit_attempts,
        po.transmitted_at,
        po.shipped_at,
        po.delivered_at,
        po.created_at,
        CASE
            WHEN po.delivered_at IS NOT NULL THEN 'delivered'
            WHEN po.fulfillment_status = 'shipped' THEN 'shipped'
            WHEN po.fulfillment_status IS NOT NULL THEN 'at_pharmacy'
            WHEN po.transmit_status = 'failed' THEN 'failed'
            WHEN po.transmit_status = 'sent' THEN 'sent'
            ELSE 'pending'
        END::text AS order_state,
        -- This order's position in the patient's own order history: 1 is their
        -- first fill, 2+ is a refill. Computed over every order the patient has,
        -- so it stays correct no matter how the list below is filtered or paged.
        ROW_NUMBER() OVER (PARTITION BY rx.patient_id ORDER BY po.created_at)::int AS refill_number,
        rx.id AS prescription_id,
        rx.molecule, rx.strength, rx.dose_option, rx.days_supply, rx.refills,
        rx.carrier, rx.sig, rx.lines,
        pt.id AS patient_id, pt.first_name, pt.last_name, pt.email, pt.phone,
        pt.ship_street, pt.ship_apt, pt.ship_city, pt.ship_state, pt.ship_zip,
        ph.first_name AS physician_first_name,
        ph.last_name  AS physician_last_name,
        c.id AS case_id, c.type AS case_type, c.plan,
        -- Subscription columns are NOT NULL in their table but arrive through a
        -- LEFT JOIN, so the non-nullable ones are COALESCEd rather than scanned
        -- into a non-pointer and blown up on the first order with no subscription.
        COALESCE(s.status, '')::text AS subscription_status,
        s.card_last4, s.card_brand, s.amount_cents,
        s.refunded_at, s.refund_amount_cents,
        COALESCE(s.priority_review, false)::boolean     AS priority_review,
        COALESCE(s.shipping_protection, false)::boolean AS shipping_protection
    FROM pharmacy_orders po
    JOIN prescriptions rx ON rx.id = po.prescription_id
    JOIN patients      pt ON pt.id = rx.patient_id
    JOIN cases         c  ON c.id  = rx.case_id
    LEFT JOIN physicians    ph ON ph.id = rx.physician_id
    LEFT JOIN subscriptions s  ON s.case_id = c.id
)
SELECT * FROM orders o
WHERE (sqlc.narg(state)::text IS NULL OR o.order_state = sqlc.narg(state))
  AND (sqlc.narg(pharmacy)::text IS NULL OR o.pharmacy_code = sqlc.narg(pharmacy))
  AND (sqlc.narg(search)::text IS NULL
       OR o.first_name || ' ' || o.last_name ILIKE '%' || sqlc.narg(search) || '%'
       OR o.reference_id ILIKE '%' || sqlc.narg(search) || '%'
       OR COALESCE(o.tracking_number, '') ILIKE '%' || sqlc.narg(search) || '%')
ORDER BY o.created_at DESC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: CountOrdersAdmin :one
-- Rows matching the CURRENT filters — the pager's denominator. Mirrors the WHERE
-- of ListOrdersAdmin exactly; if one changes the other must too.
WITH orders AS (
    SELECT
        po.reference_id,
        po.pharmacy_code,
        po.tracking_number,
        CASE
            WHEN po.delivered_at IS NOT NULL THEN 'delivered'
            WHEN po.fulfillment_status = 'shipped' THEN 'shipped'
            WHEN po.fulfillment_status IS NOT NULL THEN 'at_pharmacy'
            WHEN po.transmit_status = 'failed' THEN 'failed'
            WHEN po.transmit_status = 'sent' THEN 'sent'
            ELSE 'pending'
        END::text AS order_state,
        pt.first_name, pt.last_name
    FROM pharmacy_orders po
    JOIN prescriptions rx ON rx.id = po.prescription_id
    JOIN patients      pt ON pt.id = rx.patient_id
)
SELECT COUNT(*) FROM orders o
WHERE (sqlc.narg(state)::text IS NULL OR o.order_state = sqlc.narg(state))
  AND (sqlc.narg(pharmacy)::text IS NULL OR o.pharmacy_code = sqlc.narg(pharmacy))
  AND (sqlc.narg(search)::text IS NULL
       OR o.first_name || ' ' || o.last_name ILIKE '%' || sqlc.narg(search) || '%'
       OR o.reference_id ILIKE '%' || sqlc.narg(search) || '%'
       OR COALESCE(o.tracking_number, '') ILIKE '%' || sqlc.narg(search) || '%');

-- name: OrderCountsAdmin :one
-- Tallies across EVERY order, not just the requested page — the tab counts and
-- KPI tiles must not change with limit/offset or the active filter.
--
-- Each FILTER restates the full precedence of ListOrdersAdmin's CASE (delivered
-- beats shipped beats at_pharmacy beats the transmit statuses) so a row lands in
-- exactly one bucket and the tab counts sum to total.
SELECT
    COUNT(*) AS total,
    COUNT(*) FILTER (WHERE po.delivered_at IS NULL AND po.fulfillment_status IS NULL AND po.transmit_status = 'pending') AS pending,
    COUNT(*) FILTER (WHERE po.delivered_at IS NULL AND po.fulfillment_status IS NULL AND po.transmit_status = 'sent')    AS sent,
    COUNT(*) FILTER (WHERE po.delivered_at IS NULL AND po.fulfillment_status IS NOT NULL AND po.fulfillment_status <> 'shipped') AS at_pharmacy,
    COUNT(*) FILTER (WHERE po.delivered_at IS NULL AND po.fulfillment_status = 'shipped') AS shipped,
    COUNT(*) FILTER (WHERE po.delivered_at IS NOT NULL) AS delivered,
    COUNT(*) FILTER (WHERE po.delivered_at IS NULL AND po.fulfillment_status IS NULL AND po.transmit_status = 'failed') AS failed,
    COUNT(*) FILTER (WHERE po.created_at >= date_trunc('day', NOW())) AS placed_today,
    COALESCE(SUM(s.amount_cents) FILTER (WHERE po.created_at >= date_trunc('day', NOW())), 0)::bigint AS revenue_today_cents,
    -- Hours from order creation to carrier pickup, over the orders that shipped.
    COALESCE(
        AVG(EXTRACT(EPOCH FROM (po.shipped_at - po.created_at)) / 3600.0)
        FILTER (WHERE po.shipped_at IS NOT NULL),
        0
    )::float8 AS avg_hours_to_ship
FROM pharmacy_orders po
JOIN prescriptions rx ON rx.id = po.prescription_id
JOIN cases c ON c.id = rx.case_id
LEFT JOIN subscriptions s ON s.case_id = c.id;
