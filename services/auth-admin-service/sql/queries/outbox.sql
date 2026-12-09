-- name: Enqueue :exec
INSERT INTO outbox_events (id, topic, payload, created_at) VALUES ($1, $2, $3, $4);
