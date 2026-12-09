-- name: CreateGate :one
INSERT INTO gates (owner_user_id, name, township, phone, kyc_object_key, status)
VALUES ($1, $2, $3, $4, $5, $6) RETURNING *;

-- name: Gate :one
SELECT * FROM gates WHERE id = $1 FOR UPDATE;

-- name: ListGates :many
SELECT * FROM gates ORDER BY created_at, id;

-- name: SaveGate :execrows
UPDATE gates SET status = $2, reviewed_by = $3, reviewed_at = $4, updated_at = now() WHERE id = $1;
