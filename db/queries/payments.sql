-- name: CreatePayment :exec
INSERT INTO payments (
    stripe_invoice_id, patient_id, subscription_id,
    amount_cents, hosted_invoice_url, paid_at
) VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (stripe_invoice_id) DO NOTHING;

-- name: ListPaymentsByPatientID :many
SELECT * FROM payments
WHERE patient_id = $1
ORDER BY paid_at DESC;
