-- name: CreatePatient :one
INSERT INTO patients (
    user_id, first_name, last_name, date_of_birth, sex_at_birth, email, phone, ship_state
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
) RETURNING *;

-- name: UpdatePatient :one
-- Edit-before-payment: refresh the patient's identity/shipping fields (email is the
-- account key and stays immutable here).
UPDATE patients SET
    first_name = $2, last_name = $3, date_of_birth = $4,
    sex_at_birth = $5, phone = $6, ship_state = $7
WHERE id = $1
RETURNING *;

-- name: UpdatePatientShippingAddress :one
-- Captured at checkout: the delivery address for the pharmacy send.
UPDATE patients SET
    ship_street = $2, ship_apt = $3, ship_city = $4, ship_state = $5, ship_zip = $6
WHERE id = $1
RETURNING *;

-- name: GetPatientByID :one
SELECT * FROM patients WHERE id = $1;

-- name: GetPatientByUserID :one
SELECT * FROM patients WHERE user_id = $1;

-- Shared roster shape. Every patient collapsed to ONE row, with the three
-- one-to-many relationships already resolved:
--   lc  — most-recent non-draft case. The "latest case" column, and via its
--         intake the start/goal weight.
--   sub — most-recent subscription. This drives the patient's LIFECYCLE status.
--         Case status is a clinical event, not a lifecycle state: a paying
--         patient whose refill is rejected is still active, and a patient who
--         cancels stays "approved" on their newest case forever.
--   cc  — case tallies, so the roster can badge open clinical work without a
--         second round-trip.
--
-- Written as a CTE so the filters and ORDER BY below can reference the derived
-- columns (lifecycle_status, months_on_plan) by name instead of repeating the
-- expressions in four places.

-- name: ListPatientsAdmin :many
WITH roster AS (
    SELECT
        p.id, p.first_name, p.last_name, p.email, p.date_of_birth, p.sex_at_birth,
        p.ship_state, p.created_at,
        -- COALESCE so a caseless patient (LEFT JOIN -> NULL) still scans into string.
        COALESCE(lc.plan, '')::text AS plan,
        COALESCE(lc.status, '')::text AS case_status,
        COALESCE(lc.type, '')::text AS case_type,
        -- Emitted as text, '' when absent. sqlc infers NOT NULL from the base
        -- column (a PK), ignoring the LEFT JOIN, so a raw lc.id would scan NULL
        -- into a non-pointer and blow up on the first caseless patient.
        COALESCE(lc.id::text, '')::text AS case_id,
        ph.first_name AS physician_first_name, ph.last_name AS physician_last_name,
        i.weight_lb, i.answers,
        u.updated_at AS user_updated_at,
        COALESCE(sub.status, '')::text AS subscription_status,
        COALESCE(sub.plan, '')::text AS subscription_plan,
        sub.current_period_end AS subscription_current_period_end,
        -- The resolved lifecycle status: subscription first, case as the fallback
        -- for patients who have not subscribed yet. Filters and sort use this.
        COALESCE(NULLIF(sub.status, ''), lc.status, '')::text AS lifecycle_status,
        -- 1-based months elapsed on the plan; 0 with no subscription.
        COALESCE(
            CASE WHEN sub.status IS NULL THEN 0 ELSE
                (DATE_PART('year', AGE(NOW(), sub.started_at)) * 12
                 + DATE_PART('month', AGE(NOW(), sub.started_at)))::int + 1
            END, 0)::int AS months_on_plan,
        COALESCE(cc.total, 0)::int AS case_count,
        COALESCE(cc.open_count, 0)::int AS open_case_count
    FROM patients p
    LEFT JOIN LATERAL (
        SELECT c.id, c.plan, c.status, c.type, c.reviewed_by, c.intake_id
        FROM cases c
        WHERE c.patient_id = p.id AND c.status NOT IN ('draft', 'awaiting_payment')
        ORDER BY c.created_at DESC
        LIMIT 1
    ) lc ON TRUE
    LEFT JOIN LATERAL (
        SELECT s.status, s.plan, s.started_at, s.current_period_end
        FROM subscriptions s
        WHERE s.patient_id = p.id
        ORDER BY s.started_at DESC
        LIMIT 1
    ) sub ON TRUE
    LEFT JOIN LATERAL (
        SELECT
            COUNT(*)::int AS total,
            COUNT(*) FILTER (
                WHERE c.status IN (
                    'awaiting_doctor_review', 'awaiting_info',
                    'awaiting_patient_response', 'awaiting_checkin'
                )
            )::int AS open_count
        FROM cases c
        WHERE c.patient_id = p.id AND c.status NOT IN ('draft', 'awaiting_payment')
    ) cc ON TRUE
    LEFT JOIN physicians ph ON ph.id = lc.reviewed_by
    LEFT JOIN intakes i ON i.id = lc.intake_id
    LEFT JOIN users u ON u.id = p.user_id
)
SELECT * FROM roster r
WHERE (sqlc.narg(search)::text IS NULL
    OR r.first_name ILIKE '%' || sqlc.narg(search) || '%'
    OR r.last_name ILIKE '%' || sqlc.narg(search) || '%'
    OR r.email ILIKE '%' || sqlc.narg(search) || '%'
    OR r.ship_state ILIKE '%' || sqlc.narg(search) || '%')
  AND (sqlc.narg(status)::text IS NULL OR r.lifecycle_status = sqlc.narg(status)::text)
  -- Saved segments. Server-side because the roster pages: filtering these in the
  -- browser would only ever match rows already on screen.
  AND (sqlc.narg(segment)::text IS NULL OR CASE sqlc.narg(segment)::text
        WHEN 'month2_risk'     THEN r.lifecycle_status = 'active' AND r.months_on_plan = 2
        WHEN 'checkin_due'     THEN r.lifecycle_status = 'active' AND r.months_on_plan >= 3
                                    AND r.months_on_plan % 3 = 0
        WHEN 'checkin_overdue' THEN r.lifecycle_status = 'paused' OR r.case_status = 'awaiting_checkin'
        WHEN 'refill_rejected' THEN r.lifecycle_status = 'active' AND r.case_status = 'rejected'
        WHEN 'winback'         THEN r.lifecycle_status = 'canceled'
        WHEN 'payment_failed'  THEN r.lifecycle_status = 'past_due'
        WHEN 'no_portal_14d'   THEN r.user_updated_at IS NULL
                                    OR r.user_updated_at < NOW() - INTERVAL '14 days'
        ELSE TRUE
      END)
-- One CASE arm per (key, direction). Text and timestamp arms must stay separate:
-- a single CASE cannot return mixed types. created_at is the stable tiebreak.
ORDER BY
    CASE WHEN sqlc.arg(sort_key)::text = 'name' AND sqlc.arg(sort_dir)::text = 'asc'
         THEN lower(r.first_name || ' ' || r.last_name) END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'name' AND sqlc.arg(sort_dir)::text = 'desc'
         THEN lower(r.first_name || ' ' || r.last_name) END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'status' AND sqlc.arg(sort_dir)::text = 'asc'
         THEN r.lifecycle_status END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'status' AND sqlc.arg(sort_dir)::text = 'desc'
         THEN r.lifecycle_status END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'plan' AND sqlc.arg(sort_dir)::text = 'asc'
         THEN COALESCE(NULLIF(r.subscription_plan, ''), r.plan) END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'plan' AND sqlc.arg(sort_dir)::text = 'desc'
         THEN COALESCE(NULLIF(r.subscription_plan, ''), r.plan) END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'state' AND sqlc.arg(sort_dir)::text = 'asc'
         THEN r.ship_state END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'state' AND sqlc.arg(sort_dir)::text = 'desc'
         THEN r.ship_state END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'month' AND sqlc.arg(sort_dir)::text = 'asc'
         THEN r.months_on_plan END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'month' AND sqlc.arg(sort_dir)::text = 'desc'
         THEN r.months_on_plan END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'joined_at' AND sqlc.arg(sort_dir)::text = 'asc'
         THEN r.created_at END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'joined_at' AND sqlc.arg(sort_dir)::text = 'desc'
         THEN r.created_at END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'last_active' AND sqlc.arg(sort_dir)::text = 'asc'
         THEN r.user_updated_at END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_key)::text = 'last_active' AND sqlc.arg(sort_dir)::text = 'desc'
         THEN r.user_updated_at END DESC NULLS LAST,
    r.created_at DESC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);


-- name: CountPatientsAdmin :one
-- Must apply the SAME search/status/segment filters as ListPatientsAdmin, or the
-- pager's total lies about how many pages there are.
WITH roster AS (
    SELECT
        p.first_name, p.last_name, p.email, p.ship_state,
        COALESCE(lc.status, '')::text AS case_status,
        u.updated_at AS user_updated_at,
        COALESCE(NULLIF(sub.status, ''), lc.status, '')::text AS lifecycle_status,
        COALESCE(
            CASE WHEN sub.status IS NULL THEN 0 ELSE
                (DATE_PART('year', AGE(NOW(), sub.started_at)) * 12
                 + DATE_PART('month', AGE(NOW(), sub.started_at)))::int + 1
            END, 0)::int AS months_on_plan
    FROM patients p
    LEFT JOIN LATERAL (
        SELECT c.status FROM cases c
        WHERE c.patient_id = p.id AND c.status NOT IN ('draft', 'awaiting_payment')
        ORDER BY c.created_at DESC LIMIT 1
    ) lc ON TRUE
    LEFT JOIN LATERAL (
        SELECT s.status, s.started_at FROM subscriptions s
        WHERE s.patient_id = p.id ORDER BY s.started_at DESC LIMIT 1
    ) sub ON TRUE
    LEFT JOIN users u ON u.id = p.user_id
)
SELECT COUNT(*) FROM roster r
WHERE (sqlc.narg(search)::text IS NULL
    OR r.first_name ILIKE '%' || sqlc.narg(search) || '%'
    OR r.last_name ILIKE '%' || sqlc.narg(search) || '%'
    OR r.email ILIKE '%' || sqlc.narg(search) || '%'
    OR r.ship_state ILIKE '%' || sqlc.narg(search) || '%')
  AND (sqlc.narg(status)::text IS NULL OR r.lifecycle_status = sqlc.narg(status)::text)
  AND (sqlc.narg(segment)::text IS NULL OR CASE sqlc.narg(segment)::text
        WHEN 'month2_risk'     THEN r.lifecycle_status = 'active' AND r.months_on_plan = 2
        WHEN 'checkin_due'     THEN r.lifecycle_status = 'active' AND r.months_on_plan >= 3
                                    AND r.months_on_plan % 3 = 0
        WHEN 'checkin_overdue' THEN r.lifecycle_status = 'paused' OR r.case_status = 'awaiting_checkin'
        WHEN 'refill_rejected' THEN r.lifecycle_status = 'active' AND r.case_status = 'rejected'
        WHEN 'winback'         THEN r.lifecycle_status = 'canceled'
        WHEN 'payment_failed'  THEN r.lifecycle_status = 'past_due'
        WHEN 'no_portal_14d'   THEN r.user_updated_at IS NULL
                                    OR r.user_updated_at < NOW() - INTERVAL '14 days'
        ELSE TRUE
      END);

-- name: PatientCountsAdmin :one
-- Roster tallies across EVERY patient — ignoring the current page AND the current
-- filters. The KPI strip, status tabs and segment pills show totals for the whole
-- roster, so they must not shrink when the user pages or filters.
-- past_due_* is split by plan because MRR-at-risk needs the plan mix, and pricing
-- lives on the frontend (one source of truth for money).
WITH roster AS (
    SELECT
        COALESCE(lc.status, '')::text AS case_status,
        u.updated_at AS user_updated_at,
        COALESCE(NULLIF(sub.status, ''), lc.status, '')::text AS lifecycle_status,
        COALESCE(NULLIF(sub.plan, ''), lc.plan, '')::text AS plan,
        COALESCE(
            CASE WHEN sub.status IS NULL THEN 0 ELSE
                (DATE_PART('year', AGE(NOW(), sub.started_at)) * 12
                 + DATE_PART('month', AGE(NOW(), sub.started_at)))::int + 1
            END, 0)::int AS months_on_plan
    FROM patients p
    LEFT JOIN LATERAL (
        SELECT c.status, c.plan FROM cases c
        WHERE c.patient_id = p.id AND c.status NOT IN ('draft', 'awaiting_payment')
        ORDER BY c.created_at DESC LIMIT 1
    ) lc ON TRUE
    LEFT JOIN LATERAL (
        SELECT s.status, s.plan, s.started_at FROM subscriptions s
        WHERE s.patient_id = p.id ORDER BY s.started_at DESC LIMIT 1
    ) sub ON TRUE
    LEFT JOIN users u ON u.id = p.user_id
)
SELECT
    COUNT(*)::int AS total,
    COUNT(*) FILTER (WHERE lifecycle_status = 'active')::int AS active,
    COUNT(*) FILTER (WHERE lifecycle_status = 'paused')::int AS paused,
    COUNT(*) FILTER (WHERE lifecycle_status = 'canceled')::int AS canceled,
    COUNT(*) FILTER (WHERE lifecycle_status = 'past_due')::int AS past_due,
    COUNT(*) FILTER (WHERE lifecycle_status = 'rejected')::int AS denied,
    COUNT(*) FILTER (WHERE lifecycle_status IN (
        'awaiting_doctor_review', 'awaiting_info',
        'awaiting_patient_response', 'awaiting_checkin', ''
    ))::int AS pending,
    COUNT(*) FILTER (WHERE months_on_plan = 1)::int AS month1,
    COUNT(*) FILTER (WHERE months_on_plan = 2)::int AS month2,
    COUNT(*) FILTER (WHERE lifecycle_status = 'active' AND months_on_plan = 2)::int AS seg_month2_risk,
    COUNT(*) FILTER (WHERE lifecycle_status = 'active' AND months_on_plan >= 3
                       AND months_on_plan % 3 = 0)::int AS seg_checkin_due,
    COUNT(*) FILTER (WHERE lifecycle_status = 'paused'
                       OR case_status = 'awaiting_checkin')::int AS seg_checkin_overdue,
    COUNT(*) FILTER (WHERE lifecycle_status = 'active'
                       AND case_status = 'rejected')::int AS seg_refill_rejected,
    COUNT(*) FILTER (WHERE lifecycle_status = 'canceled')::int AS seg_winback,
    COUNT(*) FILTER (WHERE lifecycle_status = 'past_due')::int AS seg_payment_failed,
    COUNT(*) FILTER (WHERE user_updated_at IS NULL
                       OR user_updated_at < NOW() - INTERVAL '14 days')::int AS seg_no_portal_14d,
    COUNT(*) FILTER (WHERE lifecycle_status = 'past_due' AND plan = 'monthly')::int AS past_due_monthly,
    COUNT(*) FILTER (WHERE lifecycle_status = 'past_due' AND plan = 'three_month')::int AS past_due_three_month,
    COUNT(*) FILTER (WHERE lifecycle_status = 'past_due' AND plan = 'six_month')::int AS past_due_six_month,
    COUNT(*) FILTER (WHERE lifecycle_status = 'past_due' AND plan = 'twelve_month')::int AS past_due_twelve_month
FROM roster;
