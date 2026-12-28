-- name: CreateAuditLog :exec
INSERT INTO audit_logs (brand_id, actor_member_id, actor_name, action, detail)
VALUES (@brand_id, @actor_member_id, @actor_name, @action, @detail);

-- name: ListAuditLogs :many
SELECT * FROM audit_logs ORDER BY id DESC LIMIT @max_rows;
