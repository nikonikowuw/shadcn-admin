-- name: GetUserStats :one
SELECT
  COUNT(*)::bigint AS total,
  COUNT(*) FILTER (WHERE status = 'active')::bigint AS active,
  COUNT(*) FILTER (WHERE status = 'disabled')::bigint AS disabled
FROM users;

-- name: CountActiveAPIKeys :one
SELECT COUNT(*)::bigint
FROM api_keys k
INNER JOIN users u ON u.id = k.user_id
WHERE k.revoked_at IS NULL
  AND (k.expires_at IS NULL OR k.expires_at > @now::timestamptz)
  AND u.status = 'active';

-- name: GetLoginStatsInRange :one
SELECT
  COUNT(*)::bigint AS total,
  COUNT(*) FILTER (WHERE status = 'success')::bigint AS success,
  COUNT(*) FILTER (WHERE status = 'failed')::bigint AS failed
FROM login_logs
WHERE event = 'login'
  AND created_at >= @start_at::timestamptz
  AND created_at < @end_at::timestamptz;

-- name: GetOperationTrend :many
SELECT
  to_char(date_trunc('day', created_at AT TIME ZONE @tz::text), 'YYYY-MM-DD')::text AS day,
  COUNT(*)::bigint AS total,
  COUNT(*) FILTER (WHERE status_code < 400)::bigint AS success,
  COUNT(*) FILTER (WHERE status_code >= 400)::bigint AS failed
FROM operation_logs
WHERE created_at >= @start_at::timestamptz
  AND created_at < @end_at::timestamptz
GROUP BY day
ORDER BY day ASC;

-- name: ListRecentLogins :many
SELECT
  id,
  email,
  event,
  status,
  client_ip,
  fail_reason,
  created_at
FROM login_logs
ORDER BY created_at DESC, id DESC
LIMIT @row_limit::int;
