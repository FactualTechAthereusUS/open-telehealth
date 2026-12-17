-- name: CreatePhysician :one
INSERT INTO physicians (
    user_id, npi, dea, dea_exp, credentials, first_name, last_name
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
) RETURNING *;

-- name: GetPhysicianByID :one
SELECT * FROM physicians WHERE id = $1;

-- name: GetPhysicianByUserID :one
SELECT * FROM physicians WHERE user_id = $1;

-- name: ListPhysicians :many
SELECT * FROM physicians ORDER BY created_at DESC LIMIT $1 OFFSET $2;

-- name: AddPhysicianLicense :one
INSERT INTO physician_licenses (
    physician_id, state, license_number, expires_at
) VALUES (
    $1, $2, $3, $4
) RETURNING *;

-- name: ListLicensesByPhysician :many
SELECT * FROM physician_licenses WHERE physician_id = $1 ORDER BY state ASC;
