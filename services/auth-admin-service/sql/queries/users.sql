-- name: LockIdentity :exec
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(identity)::text, 0));

-- name: UserByID :one
SELECT * FROM users WHERE id = $1 FOR UPDATE;

-- name: UserByEmail :one
SELECT * FROM users WHERE email = $1 FOR UPDATE;

-- name: UserByGoogleSubject :one
SELECT * FROM users WHERE google_sub = $1 FOR UPDATE;

-- name: CreateUser :one
INSERT INTO users (email, full_name, roles, gate_id, token_version, is_active, google_sub, phone, avatar_object_key)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING *;

-- name: SaveUser :execrows
UPDATE users SET full_name = $2, roles = $3, gate_id = $4, token_version = $5,
    is_active = $6, google_sub = $7, phone = $8, avatar_object_key = $9, updated_at = now() WHERE id = $1;
