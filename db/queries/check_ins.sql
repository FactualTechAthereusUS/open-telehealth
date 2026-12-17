-- name: CreateCheckIn :one
-- Opens a new pending check-in for a patient's 90-day cycle. The ticker worker calls
-- this; the partial unique index (status IN pending/submitted) keeps it idempotent.
INSERT INTO check_ins (patient_id, cycle_index, schema_version, due_at)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetPendingCheckInByPatientID :one
-- The patient's current fillable check-in (what GET /patient/check-in returns).
SELECT * FROM check_ins
WHERE patient_id = $1 AND status = 'pending'
ORDER BY created_at DESC
LIMIT 1;

-- name: GetLatestCheckInByPatientID :one
-- Most recent check-in of any status — used by the physician continuation review to
-- show the last answers (incl. the quick re-sign flavor).
SELECT * FROM check_ins
WHERE patient_id = $1
ORDER BY created_at DESC
LIMIT 1;

-- name: SubmitCheckIn :one
-- Patient submits their pending check-in. patient_id guards ownership; status guards
-- against double-submit. answers is the self-describing JSONB array.
UPDATE check_ins
SET answers = $2, status = 'submitted', submitted_at = NOW()
WHERE id = $1 AND patient_id = $3 AND status = 'pending'
RETURNING *;

-- name: ListSubmittedCheckInsForStates :many
-- The physician continuation queue: submitted (not-yet-reviewed) check-ins for patients
-- in the given licensed states, plus the card's basic fields (identity, plan, latest dose,
-- box number, baseline weight). LATERAL "latest" joins so a patient with >1 subscription /
-- case / intake can't multiply rows. One row per submitted check-in, oldest first.
SELECT
    ci.id, ci.patient_id, ci.cycle_index, ci.schema_version, ci.status,
    ci.due_at, ci.submitted_at, ci.answers,
    p.first_name, p.last_name, p.ship_state,
    COALESCE(s.product, '') AS product,
    COALESCE(s.plan, '') AS plan,
    COALESCE(rx.strength, '') AS dose_strength,
    COALESCE(lc.box_sequence, 0)::int AS box_sequence,
    COALESCE(bi.weight_lb::text, '')::text AS baseline_weight_lb
FROM check_ins ci
JOIN patients p ON p.id = ci.patient_id
LEFT JOIN LATERAL (
    SELECT product, plan FROM subscriptions WHERE patient_id = ci.patient_id
    ORDER BY created_at DESC LIMIT 1
) s ON true
LEFT JOIN LATERAL (
    SELECT strength FROM prescriptions WHERE patient_id = ci.patient_id
    ORDER BY created_at DESC LIMIT 1
) rx ON true
LEFT JOIN LATERAL (
    SELECT box_sequence FROM cases WHERE patient_id = ci.patient_id
    ORDER BY box_sequence DESC, created_at DESC LIMIT 1
) lc ON true
LEFT JOIN LATERAL (
    SELECT weight_lb FROM intakes WHERE patient_id = ci.patient_id
    ORDER BY created_at ASC LIMIT 1
) bi ON true
WHERE p.ship_state = ANY(sqlc.arg(states)::text[])
  AND ci.status = 'submitted'
  -- Only surface a check-in the physician can actually act on: the patient must have a
  -- box held awaiting this check-in (status 'awaiting_checkin', which is only ever created
  -- on invoice.paid — so it's a PAID held box). Without this gate an orphan or early check-in
  -- (patient answered before the renewal payment landed) would show, and any approve attempt
  -- would 409. Reverse-order case is handled naturally: the check-in appears once payment
  -- lands and the held box exists.
  AND EXISTS (
      SELECT 1 FROM cases hc
      WHERE hc.patient_id = ci.patient_id AND hc.status = 'awaiting_checkin'
  )
ORDER BY ci.submitted_at ASC;

-- name: ListCheckInsByPatientID :many
-- All check-ins for a patient, newest first — the physician modal's scrollable history.
SELECT * FROM check_ins
WHERE patient_id = $1
ORDER BY created_at DESC;

-- name: GetCheckInByID :one
-- A single check-in by id — the physician continuation-approval path loads it to
-- verify it's submitted before releasing the patient's held box.
SELECT * FROM check_ins WHERE id = $1;

-- name: MarkCheckInReviewed :one
-- Records the physician's continuation approval: the check-in flips submitted →
-- reviewed, stamped with the reviewing physician, the signed box's case id, and the
-- review time. The status = 'submitted' guard makes a double-approve a no-op.
UPDATE check_ins
SET status = 'reviewed', reviewed_by = $2, case_id = $3, reviewed_at = NOW()
WHERE id = $1 AND status = 'submitted'
RETURNING *;
