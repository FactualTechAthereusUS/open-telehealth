-- name: ListPharmacyCoverage :many
-- One row per (pharmacy, served state) for active pharmacies. The prescribing
-- routing resolver builds its coverage map from this.
SELECT p.code, ps.state
FROM pharmacy_states ps
JOIN pharmacies p ON p.id = ps.pharmacy_id
WHERE p.status = 'active'
ORDER BY p.code, ps.state;

-- name: ListPharmacyPolicies :many
-- One row per active pharmacy that has a policy. Drives Rx generation and the
-- box/refill cadence (see internal/domain PharmacyPolicy).
SELECT p.code AS pharmacy, pp.honors_refills, pp.sealed_bud_days, pp.puncture_bud_days, pp.max_rx_per_month
FROM pharmacy_policies pp
JOIN pharmacies p ON p.id = pp.pharmacy_id
WHERE p.status = 'active'
ORDER BY p.code;

-- name: ListPharmaciesAdmin :many
-- The admin pharmacy-operations roster: every partner (active or not) with the
-- config that decides whether it can fill anything — served states, the products
-- it is routed for, and its policy.
--
-- Every LEFT JOINed value is COALESCEd. sqlc infers nullability from the BASE
-- column and ignores the LEFT JOIN, so an un-guarded pharmacy_policies column
-- (all NOT NULL in its own DDL) is emitted as a non-pointer and panics on the
-- first partner without a policy — which today is Partner B and Partner C.
-- has_policy is what tells the caller "0 means unconfigured, not zero days".
SELECT
    p.code,
    p.name,
    p.integration,
    p.status,
    p.created_at,
    COALESCE(st.states_covered, 0)::int              AS states_covered,
    COALESCE(f.products, ARRAY[]::text[])::text[]    AS products,
    COALESCE(f.is_primary, FALSE)::bool              AS is_primary,
    (pp.id IS NOT NULL)::bool                        AS has_policy,
    COALESCE(pp.honors_refills, FALSE)::bool         AS honors_refills,
    COALESCE(pp.sealed_bud_days, 0)::int             AS sealed_bud_days,
    COALESCE(pp.puncture_bud_days, 0)::int           AS puncture_bud_days,
    COALESCE(pp.max_rx_per_month, 0)::int            AS max_rx_per_month
FROM pharmacies p
LEFT JOIN pharmacy_policies pp ON pp.pharmacy_id = p.id
LEFT JOIN LATERAL (
    SELECT COUNT(*)::int AS states_covered
    FROM pharmacy_states ps
    WHERE ps.pharmacy_id = p.id
) st ON TRUE
LEFT JOIN LATERAL (
    SELECT ARRAY_AGG(fo.product ORDER BY fo.priority, fo.product)::text[] AS products,
           BOOL_OR(fo.priority = 0)                                       AS is_primary
    FROM formulations fo
    WHERE fo.pharmacy_id = p.id AND fo.status = 'active'
) f ON TRUE
ORDER BY p.code;

-- name: PharmacyOrderCountsAdmin :many
-- Fulfillment tallies per partner, one row per distinct lifecycle combination.
-- The service folds these into count maps so the status enums are never written
-- down a second time on the Go side and can never drift from the DB.
SELECT
    po.pharmacy_code,
    po.transmit_status,
    COALESCE(po.fulfillment_status, '')::text AS fulfillment_status,
    (po.delivered_at IS NOT NULL)::bool       AS delivered,
    (po.shipped_at IS NOT NULL)::bool         AS shipped,
    COUNT(*)::int                             AS orders
FROM pharmacy_orders po
GROUP BY 1, 2, 3, 4, 5;

-- name: PharmacyPrepTimeAdmin :many
-- Ingredients for average prep time, NOT the average itself: the caller divides
-- the summed hours by the shipped count so a blended figure across partners is a
-- real weighted average rather than an average of averages.
SELECT
    po.pharmacy_code,
    COUNT(*)::int AS shipped_orders,
    COALESCE(SUM(EXTRACT(EPOCH FROM (po.shipped_at - po.transmitted_at)) / 3600.0), 0)::float8 AS prep_hours_sum
FROM pharmacy_orders po
WHERE po.shipped_at IS NOT NULL
  AND po.transmitted_at IS NOT NULL
  AND po.shipped_at >= NOW() - INTERVAL '30 days'
GROUP BY 1;

-- name: PharmacyThroughput30dAdmin :many
-- One row per (partner, day) for the last 30 days including empty days, so the
-- sparkline has a fixed-length series and no client-side gap filling.
SELECT
    p.code,
    d::date       AS day,
    COUNT(po.id)::int AS orders
FROM pharmacies p
CROSS JOIN generate_series((NOW() - INTERVAL '29 days')::date, NOW()::date, INTERVAL '1 day') d
LEFT JOIN pharmacy_orders po
       ON po.pharmacy_code = p.code
      AND po.created_at::date = d::date
GROUP BY p.code, d
ORDER BY p.code, d;

-- name: ListPharmacyEventsAdmin :many
-- The activity feed, derived from the timestamps pharmacy_orders already keeps.
-- There is no events table and this does not need one — every row here is a fact
-- the fulfillment record recorded when it happened.
SELECT e.pharmacy_code, e.kind, e.at, e.reference_id, e.detail
FROM (
    SELECT pharmacy_code, 'transmitted'::text AS kind, transmitted_at AS at, reference_id,
           COALESCE(external_order_id, '')::text AS detail
    FROM pharmacy_orders WHERE transmitted_at IS NOT NULL
    UNION ALL
    SELECT pharmacy_code, 'status'::text, status_updated_at, reference_id,
           COALESCE(fulfillment_status, '')::text
    FROM pharmacy_orders WHERE status_updated_at IS NOT NULL
    UNION ALL
    SELECT pharmacy_code, 'shipped'::text, shipped_at, reference_id,
           COALESCE(tracking_number, '')::text
    FROM pharmacy_orders WHERE shipped_at IS NOT NULL
    UNION ALL
    SELECT pharmacy_code, 'delivered'::text, delivered_at, reference_id, ''::text
    FROM pharmacy_orders WHERE delivered_at IS NOT NULL
    UNION ALL
    SELECT pharmacy_code, 'failed'::text, updated_at, reference_id,
           COALESCE(last_error, '')::text
    FROM pharmacy_orders WHERE transmit_status = 'failed'
) e
ORDER BY e.at DESC
LIMIT $1;

-- name: PharmacyUnservedStatesAdmin :many
-- The dead zone: states a physician is licensed to prescribe in, but where no
-- ROUTABLE pharmacy can fill. Routable = active AND holding at least one active
-- formulation — a partner with no formulation is never selected by the resolver
-- no matter how many states it is licensed for.
--
-- The universe is physician_licenses rather than pharmacy_states, because a
-- state NO partner is licensed for (Arkansas today) would otherwise vanish from
-- the answer entirely — the worst case reported as no problem. It is also not a
-- hardcoded 50-plus-DC list, so it tracks the footprint we actually operate in.
--
-- Today this returns LifeFile's 15 exclusions: we can prescribe there and
-- cannot dispense there.
SELECT DISTINCT pl.state
FROM physician_licenses pl
WHERE pl.status = 'active'
  AND pl.state NOT IN (
    SELECT ps.state
    FROM pharmacy_states ps
    JOIN pharmacies p ON p.id = ps.pharmacy_id
    WHERE p.status = 'active'
      AND EXISTS (
          SELECT 1 FROM formulations f
          WHERE f.pharmacy_id = p.id AND f.status = 'active'
      )
)
ORDER BY 1;

-- name: SetPharmacyStatusAdmin :one
-- The pause/resume switch. 'inactive' removes the partner from ListPharmacyCoverage
-- and ListFormulations, so the routing resolver stops selecting it for new
-- prescriptions — this is a live operational kill switch, not a display flag.
UPDATE pharmacies
SET status = $2
WHERE code = $1
RETURNING code, name, integration, status;
