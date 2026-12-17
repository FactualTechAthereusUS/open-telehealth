-- name: InsertUserAttribution :exec
-- First-touch: never overwrites the original ad click for a patient.
INSERT INTO user_attribution (
    patient_id, fbclid, gclid, ttclid,
    utm_source, utm_medium, utm_campaign, utm_content, utm_term, utm_id,
    affiliate_ref, landing_url, landing_referer, landing_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
ON CONFLICT (patient_id) DO NOTHING;

-- name: GetUserAttribution :one
SELECT * FROM user_attribution WHERE patient_id = $1;

-- name: InsertMetaAttribution :exec
-- One snapshot per (provider, payment_intent). A retry can't duplicate the row.
INSERT INTO meta_attribution (
    provider, provider_payment_id, patient_id,
    fbc, fbp, client_ip_address, client_user_agent
) VALUES ($1,$2,$3,$4,$5,$6,$7)
ON CONFLICT (provider, provider_payment_id) DO NOTHING;

-- name: GetMetaAttribution :one
SELECT * FROM meta_attribution
WHERE provider = $1 AND provider_payment_id = $2;

-- name: MarkMetaAttributionSent :exec
UPDATE meta_attribution
SET sent_to_meta = TRUE, sent_at = NOW()
WHERE provider = $1 AND provider_payment_id = $2;
