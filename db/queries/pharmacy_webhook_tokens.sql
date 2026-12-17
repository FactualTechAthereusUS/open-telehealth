-- name: GetActiveWebhookTokenHash :one
-- The SHA-256 hex hash of the active shared secret for a pharmacy + environment.
-- Used to authenticate inbound status webhooks.
SELECT token_hash FROM pharmacy_webhook_tokens
WHERE pharmacy_code = $1 AND environment = $2 AND status = 'active';
