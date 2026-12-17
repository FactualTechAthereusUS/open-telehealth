-- name: CreateIntake :one
INSERT INTO intakes (
    patient_id,
    height_in, weight_lb, bmi,
    mtc_history, men2_history,
    hypersensitivity_glp1, hypersensitivity_substance,
    pregnant_or_breastfeeding, trying_to_conceive,
    active_pancreatitis, type1_diabetes, dka_history,
    pancreatitis_history,
    comorbidities,
    glp1_use, glp1_last_injection_date, glp1_months_on_therapy, glp1_medication_name,
    current_medications, allergies, medical_conditions, past_surgeries,
    answers, schema_version
) VALUES (
    $1,
    $2, $3, $4,
    $5, $6,
    $7, $8,
    $9, $10,
    $11, $12, $13,
    $14,
    $15,
    $16, $17, $18, $19,
    $20, $21, $22, $23,
    $24, $25
) RETURNING *;

-- name: GetIntakeByID :one
SELECT * FROM intakes WHERE id = $1;

-- name: UpdateIntakeAnswers :one
-- Edit-before-payment: replace the raw answers JSONB (clinical columns are then
-- re-derived by PromoteIntakeClinical in the same transaction).
UPDATE intakes SET answers = $2 WHERE id = $1 RETURNING *;

-- name: CreateDraftIntake :one
-- Intake created at submit with the raw answers; patient is attached and clinical
-- columns are written in the same transaction (SetIntakePatient + PromoteIntake).
INSERT INTO intakes (answers, schema_version)
VALUES ($1, $2)
RETURNING *;

-- name: PromoteIntakeClinical :one
-- Submit: write the structured clinical columns the flag engine reads, mapped from
-- the collected answers.
UPDATE intakes SET
    height_in = $2, weight_lb = $3, bmi = $4,
    mtc_history = $5, men2_history = $6,
    hypersensitivity_glp1 = $7, hypersensitivity_substance = $8,
    pregnant_or_breastfeeding = $9, trying_to_conceive = $10,
    active_pancreatitis = $11, type1_diabetes = $12, dka_history = $13,
    pancreatitis_history = $14,
    comorbidities = $15,
    glp1_use = $16, glp1_last_injection_date = $17, glp1_months_on_therapy = $18, glp1_medication_name = $19,
    current_medications = $20, allergies = $21, medical_conditions = $22, past_surgeries = $23
WHERE id = $1
RETURNING *;

-- name: SetIntakePatient :one
UPDATE intakes SET patient_id = $2 WHERE id = $1 RETURNING *;
