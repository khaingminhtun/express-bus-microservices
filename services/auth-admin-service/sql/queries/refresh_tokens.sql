-- name: LockRefreshOwner :one
SELECT u.id FROM users u JOIN refresh_tokens r ON r.user_id = u.id
WHERE r.token_hash = $1 FOR UPDATE OF u;

-- name: Refresh :one
SELECT * FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE;

-- name: CreateRefresh :exec
INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, $3);

-- name: RevokeRefresh :execrows
UPDATE refresh_tokens SET revoked_at = $2 WHERE token_hash = $1;

-- name: RevokeAllRefresh :exec
UPDATE refresh_tokens SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL;

-- name: DeleteActiveRefresh :exec
DELETE FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NULL;
