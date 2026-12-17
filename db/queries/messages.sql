-- name: CreateMessage :one
INSERT INTO messages (patient_id, sender_user_id, sender_role, kind, body, attachments)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListThreadByPatient :many
-- Last ~N messages for a patient's thread, returned oldest-first for rendering.
SELECT * FROM (
    SELECT * FROM messages
    WHERE patient_id = $1
    ORDER BY created_at DESC, id DESC
    LIMIT $2
) recent
ORDER BY created_at ASC, id ASC;

-- name: CountUnreadForRecipient :one
-- Unread = messages in the thread not sent by me (the 1:1 recipient).
SELECT count(*) FROM messages
WHERE patient_id = $1 AND is_read = FALSE AND sender_user_id <> $2;

-- name: MarkThreadRead :exec
UPDATE messages
SET is_read = TRUE, read_at = NOW()
WHERE patient_id = $1 AND sender_user_id <> $2 AND is_read = FALSE;

-- name: ListNotesByPatient :many
SELECT * FROM messages
WHERE patient_id = $1 AND kind = 'note'
ORDER BY created_at DESC, id DESC;

-- name: PhysicianOwnsPatient :one
-- A physician may message a patient only if they are assigned to one of the patient's cases.
SELECT EXISTS (
    SELECT 1 FROM cases
    WHERE assigned_physician_id = $1 AND patient_id = $2
) AS owns;

-- name: ListInboxForPhysician :many
-- Physician inbox: each assigned patient + their latest message preview + unread-from-patient
-- count. last_body/last_kind are COALESCEd (non-null) and last_at is a nullable aggregate so
-- patients with no messages yet still list cleanly (LEFT JOIN nullability workaround).
SELECT
    p.id         AS patient_id,
    p.first_name AS first_name,
    p.last_name  AS last_name,
    COALESCE(lm.body, '')::text AS last_body,
    COALESCE(lm.kind, '')::text AS last_kind,
    (SELECT max(mm.created_at) FROM messages mm WHERE mm.patient_id = p.id) AS last_at,
    COALESCE(uc.cnt, 0)::bigint AS unread
FROM (SELECT DISTINCT patient_id FROM cases WHERE assigned_physician_id = $1) ap
JOIN patients p ON p.id = ap.patient_id
LEFT JOIN LATERAL (
    SELECT body, kind
    FROM messages m
    WHERE m.patient_id = p.id
    ORDER BY created_at DESC
    LIMIT 1
) lm ON TRUE
LEFT JOIN LATERAL (
    SELECT count(*) AS cnt
    FROM messages m2
    WHERE m2.patient_id = p.id AND m2.is_read = FALSE AND m2.sender_role = 'patient'
) uc ON TRUE
ORDER BY last_at DESC NULLS LAST;
