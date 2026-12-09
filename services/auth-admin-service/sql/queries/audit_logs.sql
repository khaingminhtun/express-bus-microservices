-- name: Audit :exec
INSERT INTO auth_audit_logs (actor_id, action, target_type, target_id) VALUES ($1, $2, $3, $4);
