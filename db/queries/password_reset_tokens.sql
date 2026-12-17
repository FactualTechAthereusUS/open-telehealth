-- name: CreatePasswordResetToken :one
INSERT INTO password_reset_tokens (
    user_id, token_hash, expires_at
) VALUES ($1, $2, $3) RETURNING *;

-- name: GetValidPasswordResetTokenByHash :one
SELECT * FROM password_reset_tokens
WHERE token_hash = $1 AND used_at IS NULL AND expires_at > NOW();

-- name: MarkPasswordResetTokenUsed :exec
UPDATE password_reset_tokens SET used_at = NOW() WHERE id = $1;

-- name: MarkPasswordResetTokenUsedByHash :exec
UPDATE password_reset_tokens SET used_at = NOW() WHERE token_hash = $1;

-- name: InvalidatePasswordResetTokensByUserID :exec
UPDATE password_reset_tokens SET used_at = NOW()
WHERE user_id = $1 AND used_at IS NULL;

-- name: DeleteExpiredPasswordResetTokens :execrows
DELETE FROM password_reset_tokens WHERE expires_at < NOW() OR used_at IS NOT NULL;

-- name: CountRecentPasswordResetTokensByUserID :one
SELECT COUNT(*) FROM password_reset_tokens
WHERE user_id = $1 AND created_at > $2;
