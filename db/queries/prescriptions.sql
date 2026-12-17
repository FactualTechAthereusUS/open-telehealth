-- name: CreatePrescription :one
INSERT INTO prescriptions (
    case_id, patient_id, physician_id,
    molecule, form, strength, carrier,
    sig, quantity, days_supply, refills,
    pharmacy, pharmacy_product_id,
    physician_npi, physician_dea,
    esign_content_hash, esign_attestation, esign_signed_at,
    dose_option, lines, clinical_difference_statement
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10,
    $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21
) RETURNING *;

-- name: GetPrescriptionByID :one
SELECT * FROM prescriptions WHERE id = $1;

-- name: GetPrescriptionByCaseID :one
SELECT * FROM prescriptions WHERE case_id = $1;

-- name: GetLatestPrescriptionByPatientID :one
-- The patient's most recent prescription (their current box) for the plan view.
SELECT * FROM prescriptions WHERE patient_id = $1 ORDER BY created_at DESC LIMIT 1;

-- name: ListPrescriptionsByPatientID :many
-- Admin patient-360: a patient's prescriptions with the prescribing physician name.
SELECT
    rx.id, rx.case_id, rx.molecule, rx.strength, rx.refills, rx.transmission_status, rx.created_at,
    ph.first_name AS physician_first_name, ph.last_name AS physician_last_name
FROM prescriptions rx
LEFT JOIN physicians ph ON ph.id = rx.physician_id
WHERE rx.patient_id = $1
ORDER BY rx.created_at DESC;
