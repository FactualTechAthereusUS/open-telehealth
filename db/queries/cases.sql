-- name: CreateCase :one
INSERT INTO cases (
    patient_id, intake_id, type, status, assigned_state,
    product, plan, flag_status, flag_snapshot, submitted_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
) RETURNING *;

-- name: GetCaseByID :one
SELECT * FROM cases WHERE id = $1;

-- CreateReorderCase spawns a follow-on box for a renewal payment. Pre-claimed to the
-- prior physician (sticky). ON CONFLICT on the unique invoice id makes a redelivered
-- renewal a no-op (returns no row).
-- name: CreateReorderCase :one
INSERT INTO cases (
    patient_id, intake_id, type, status, assigned_state,
    product, plan, flag_status, flag_snapshot, submitted_at,
    subscription_id, box_sequence, stripe_invoice_id,
    assigned_physician_id, claimed_at
) VALUES (
    $1, $2, 'reorder', $13, $3,
    $4, $5, $6, $7, NOW(),
    $8, $9, $10,
    $11, $12
)
ON CONFLICT (stripe_invoice_id) WHERE stripe_invoice_id IS NOT NULL DO NOTHING
RETURNING *;

-- GetLatestCaseBySubscription returns the most recent box of a plan: the reorder cases
-- linked by subscription_id, plus the original (new) case the subscription points at
-- (which predates the link). Highest box_sequence wins — its dose rung + prior
-- physician seed the next reorder.
-- name: GetLatestCaseBySubscription :one
SELECT * FROM cases
WHERE subscription_id = $1 OR id = $2
ORDER BY box_sequence DESC, created_at DESC
LIMIT 1;

-- LinkCaseToSubscription backfills the subscription link onto the original (new) case,
-- which was created before the subscription existed. Only fills a NULL — idempotent.
-- name: LinkCaseToSubscription :exec
UPDATE cases SET subscription_id = $2 WHERE id = $1 AND subscription_id IS NULL;

-- name: ClaimCaseIfUnclaimed :one
-- Sticky-claim: the first licensed physician to open a case claims it. Conditional on
-- assigned_physician_id IS NULL so two doctors racing can't both claim — the loser gets no row.
UPDATE cases SET
    assigned_physician_id = $2,
    claimed_at = NOW()
WHERE id = $1 AND assigned_physician_id IS NULL
RETURNING *;

-- name: GetCaseByPatientID :one
-- The patient portal's own most-recent case.
SELECT * FROM cases WHERE patient_id = $1 ORDER BY created_at DESC LIMIT 1;

-- GetHeldBoxByPatient returns the patient's box held awaiting its 90-day check-in: a
-- reorder case whose renewal payment has landed (carries its stripe_invoice_id) but
-- which stays out of the review queue until the check-in is approved. At most one is
-- open at a time (the check-in gates one box). The 90-day check-in approval signs it.
-- name: GetHeldBoxByPatient :one
SELECT * FROM cases
WHERE patient_id = $1 AND status = 'awaiting_checkin'
ORDER BY box_sequence DESC, created_at DESC
LIMIT 1;

-- name: ListCasesAdmin :many
-- Admin oversight: every submitted case across all states/statuses, with the
-- patient + reviewing-physician names the admin table shows. Optional status filter.
-- The intakes join supplies BMI, which the physician queue shows per row; it is a
-- LEFT JOIN because intake_id is nullable (ON DELETE SET NULL).
SELECT
    c.id, c.patient_id, c.product, c.status, c.flag_status, c.flag_snapshot, c.submitted_at,
    c.type, c.plan, c.reviewed_at,
    i.bmi,
    p.first_name, p.last_name, p.date_of_birth, p.sex_at_birth, c.assigned_state,
    ph.first_name AS physician_first_name, ph.last_name AS physician_last_name
FROM cases c
JOIN patients p ON p.id = c.patient_id
LEFT JOIN intakes i ON i.id = c.intake_id
LEFT JOIN physicians ph ON ph.id = c.reviewed_by
WHERE c.status NOT IN ('draft', 'awaiting_payment')
  AND (sqlc.narg(status)::text IS NULL OR c.status = sqlc.narg(status))
ORDER BY c.submitted_at DESC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: CountCasesAdmin :one
SELECT COUNT(*) FROM cases
WHERE status NOT IN ('draft', 'awaiting_payment')
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status));

-- name: CaseCountsAdmin :one
-- Queue tallies across EVERY case, not just the requested page — the physician
-- queue's tab counts and metric cards must not change with limit/offset.
-- flagged and reorder are separate columns from status, so they are counted
-- independently rather than as another status bucket.
SELECT
    COUNT(*) AS total,
    COUNT(*) FILTER (WHERE status = 'awaiting_doctor_review') AS awaiting_doctor_review,
    COUNT(*) FILTER (WHERE status = 'awaiting_info') AS awaiting_info,
    COUNT(*) FILTER (WHERE status = 'awaiting_patient_response') AS awaiting_patient_response,
    COUNT(*) FILTER (WHERE status = 'awaiting_checkin') AS awaiting_checkin,
    COUNT(*) FILTER (WHERE status = 'approved') AS approved,
    COUNT(*) FILTER (WHERE status = 'rejected') AS rejected,
    COUNT(*) FILTER (WHERE status = 'completed') AS completed,
    COUNT(*) FILTER (WHERE flag_status <> 'none') AS flagged,
    COUNT(*) FILTER (WHERE type = 'reorder') AS reorder,
    COUNT(*) FILTER (WHERE reviewed_at >= date_trunc('day', NOW()) AND status = 'approved') AS approved_today,
    COUNT(*) FILTER (WHERE reviewed_at >= date_trunc('day', NOW()) AND status = 'rejected') AS rejected_today,
    -- Average wait, in hours, for cases still open (nothing decided yet).
    COALESCE(
        AVG(EXTRACT(EPOCH FROM (NOW() - submitted_at)) / 3600.0)
        FILTER (WHERE status IN ('awaiting_doctor_review', 'awaiting_info', 'awaiting_patient_response', 'awaiting_checkin')),
        0
    )::float8 AS avg_open_wait_hours
FROM cases
WHERE status NOT IN ('draft', 'awaiting_payment');

-- name: ListCasesByPatientID :many
SELECT * FROM cases
WHERE patient_id = $1 AND status NOT IN ('draft', 'awaiting_payment')
ORDER BY created_at DESC;

-- name: ListCasesByPatientIDAdmin :many
-- Same rows as ListCasesByPatientID, plus the reviewing physician's name so the
-- patient-360 case list doesn't have to N+1 a lookup per case.
SELECT
    c.id, c.product, c.status, c.type, c.plan, c.created_at, c.submitted_at,
    ph.first_name AS physician_first_name,
    ph.last_name AS physician_last_name
FROM cases c
LEFT JOIN physicians ph ON ph.id = c.reviewed_by
WHERE c.patient_id = $1 AND c.status NOT IN ('draft', 'awaiting_payment')
ORDER BY c.created_at DESC;

-- name: GetPatientCaseByID :one
-- A patient's own case by id. patient_id in the WHERE is the authorization check.
SELECT * FROM cases WHERE id = $1 AND patient_id = $2;

-- name: UpdateCaseAssignedState :one
-- Edit-before-payment: keep the case's routing state in sync if the patient changed
-- their state on the intake.
UPDATE cases SET assigned_state = $2 WHERE id = $1 RETURNING *;

-- name: MarkCasePaid :one
-- Records the chosen product + plan and moves the case from awaiting_payment into the
-- doctor's review queue. The status = 'awaiting_payment' guard makes it idempotent: a
-- redelivered setup_intent.succeeded webhook (or one arriving after approval) matches
-- no row and no-ops, so an already-advanced/approved case is never reverted.
UPDATE cases SET
    product = $2,
    plan = $3,
    status = $4
WHERE id = $1 AND status = 'awaiting_payment'
RETURNING *;

-- name: RequeueCase :one
-- Patient responded to a physician's request for more info: send the case back into the
-- review queue and clear the prior request-info decision. The sticky claim
-- (assigned_physician_id) is left intact, so it returns to the same physician.
UPDATE cases SET
    status = 'awaiting_doctor_review',
    decision = NULL
WHERE id = $1
RETURNING *;

-- name: UpdateCaseDecision :one
UPDATE cases SET
    status = $2,
    decision = $3,
    reviewed_by = $4,
    reviewed_at = $5,
    reject_reason_code = $6,
    reject_reason_text = $7,
    physician_note = $8
WHERE id = $1
RETURNING *;

-- CompleteCaseByPrescriptionID closes the loop when the pharmacy reports the box
-- shipped: the prescription's case flips approved → completed. Guarded so a
-- redelivered push (or a second line's echo) is a no-op.
-- name: CompleteCaseByPrescriptionID :one
UPDATE cases
SET status = 'completed'
WHERE id = (SELECT case_id FROM prescriptions WHERE prescriptions.id = $1)
  AND status = 'approved'
RETURNING *;

-- AppendCaseInfoRequest atomically appends one Q&A round (a jsonb object) to the
-- case's info_requests thread. Atomic in SQL — no read-modify-write in Go.
-- name: AppendCaseInfoRequest :one
UPDATE cases
SET info_requests = info_requests || sqlc.arg(entry)::jsonb
WHERE id = $1
RETURNING *;

-- AnswerCaseInfoRequest merges the patient's answer into the LAST round (by the
-- turn-based state machine, the last element is always the open question while the
-- case sits in awaiting_info) and sends the case back to the review queue.
-- name: AnswerCaseInfoRequest :one
UPDATE cases
SET info_requests = jsonb_set(
        info_requests,
        ARRAY[(jsonb_array_length(info_requests) - 1)::text],
        info_requests -> (jsonb_array_length(info_requests) - 1) || sqlc.arg(answer)::jsonb
    ),
    status = 'awaiting_doctor_review'
WHERE id = $1
  AND status = 'awaiting_info'
  AND jsonb_array_length(info_requests) > 0
RETURNING *;

-- name: ListQueue :many
-- Active physician queue for the given states, with the patient/intake fields the
-- queue card needs. Sort: red flags first, then new -> returned -> reorders, oldest first.
SELECT
    c.id, c.patient_id, c.intake_id, c.type, c.status, c.assigned_state,
    c.product, c.plan, c.flag_status, c.flag_snapshot, c.submitted_at,
    p.first_name, p.last_name, p.date_of_birth, p.sex_at_birth,
    i.bmi
FROM cases c
JOIN patients p ON p.id = c.patient_id
LEFT JOIN intakes i ON i.id = c.intake_id
WHERE c.assigned_state = ANY(sqlc.arg(states)::text[])
  AND c.status IN ('awaiting_doctor_review', 'awaiting_patient_response', 'awaiting_info')
ORDER BY
    (c.flag_status = 'red') DESC,
    CASE
        WHEN c.type = 'reorder' THEN 3
        WHEN c.status IN ('awaiting_patient_response', 'awaiting_info') THEN 2
        ELSE 1
    END,
    c.submitted_at ASC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: CountQueue :one
SELECT
    COUNT(*) AS total,
    COUNT(*) FILTER (WHERE flag_status = 'red') AS red,
    COUNT(*) FILTER (WHERE flag_status = 'yellow') AS yellow
FROM cases
WHERE assigned_state = ANY(sqlc.arg(states)::text[])
  AND status IN ('awaiting_doctor_review', 'awaiting_patient_response', 'awaiting_info');

-- name: CountCasesReviewedToday :one
-- Cases this physician acted on (approve/reject/request-info sets reviewed_by +
-- reviewed_at) since midnight. Joined on user_id so the caller passes their user id.
SELECT COUNT(*)
FROM cases c
JOIN physicians ph ON ph.id = c.reviewed_by
WHERE ph.user_id = $1 AND c.reviewed_at >= date_trunc('day', now());
