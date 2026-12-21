-- name: InsertOperationLog :exec
INSERT INTO operation_logs (
  id,
  request_id,
  user_id,
  user_role,
  module,
  action,
  method,
  path,
  query,
  status_code,
  latency_ms,
  client_ip,
  user_agent,
  request_body,
  error_message,
  created_at,
  actor_email
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16,
  COALESCE((SELECT u.email FROM users u WHERE u.id = $3), '')
)
ON CONFLICT (id) DO NOTHING;

-- name: GetOperationLogByID :one
SELECT
  id,
  request_id,
  user_id,
  user_role,
  module,
  action,
  method,
  path,
  query,
  status_code,
  latency_ms,
  client_ip,
  user_agent,
  request_body,
  error_message,
  created_at,
  actor_email
FROM operation_logs
WHERE id = $1;

-- name: InsertLoginLog :exec
INSERT INTO login_logs (
  id,
  request_id,
  user_id,
  email,
  event,
  status,
  client_ip,
  user_agent,
  fail_reason,
  created_at
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
)
ON CONFLICT (id) DO NOTHING;

-- name: GetLoginLogByID :one
SELECT
  id,
  request_id,
  user_id,
  email,
  event,
  status,
  client_ip,
  user_agent,
  fail_reason,
  created_at
FROM login_logs
WHERE id = $1;

-- name: DeleteOperationLogsBefore :execrows
DELETE FROM operation_logs
WHERE id IN (
  SELECT id
  FROM operation_logs
  WHERE created_at < sqlc.arg(cutoff)::timestamptz
  LIMIT sqlc.arg(batch_size)::int
);

-- name: DeleteLoginLogsBefore :execrows
DELETE FROM login_logs
WHERE id IN (
  SELECT id
  FROM login_logs
  WHERE created_at < sqlc.arg(cutoff)::timestamptz
  LIMIT sqlc.arg(batch_size)::int
);
