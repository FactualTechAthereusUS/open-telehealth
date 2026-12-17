-- name: CreateEmailVerificationToken :one
INSERT INTO email_verification_tokens (
    user_id, token_hash, expires_at
) VALUES ($1, $2, $3) RETURNING *;

-- name: GetValidEmailVerificationTokenByHash :one
SELECT * FROM email_verification_tokens
WHERE token_hash = $1 AND used_at IS NULL AND expires_at > NOW();

-- name: MarkEmailVerificationTokenUsed :exec
UPDATE email_verification_tokens SET used_at = NOW() WHERE id = $1;

-- name: MarkEmailVerificationTokenUsedByHash :exec
UPDATE email_verification_tokens SET used_at = NOW() WHERE token_hash = $1;

-- name: InvalidateEmailVerificationTokensByUserID :exec
UPDATE email_verification_tokens SET used_at = NOW()
WHERE user_id = $1 AND used_at IS NULL;

-- name: DeleteExpiredEmailVerificationTokens :execrows
DELETE FROM email_verification_tokens WHERE expires_at < NOW() OR used_at IS NOT NULL;

-- name: CountRecentEmailVerificationTokensByUserID :one
SELECT COUNT(*) FROM email_verification_tokens
WHERE user_id = $1 AND created_at > $2;
