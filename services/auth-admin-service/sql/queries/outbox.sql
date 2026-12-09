-- name: Enqueue :exec
INSERT INTO outbox_events (id, topic, payload, created_at) VALUES ($1, $2, $3, $4);

-- name: HasStaffRevocation :one
SELECT EXISTS (
    SELECT 1 FROM outbox_events
    WHERE topic = sqlc.arg(topic)::text
      AND payload->'payload'->>'gate_id' = sqlc.arg(gate_id)::text
      AND payload->'payload'->>'user_id' = sqlc.arg(user_id)::text
      AND payload->'payload'->>'token_version' = sqlc.arg(token_version)::text
);
