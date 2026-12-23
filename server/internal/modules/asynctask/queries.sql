-- name: InsertTask :one
INSERT INTO async_tasks (
    id,
    task_type,
    queue_name,
    title,
    status,
    progress,
    stage,
    params,
    attempt,
    max_attempts,
    created_by
) VALUES (
    $1, $2, $3, $4, 'pending', 0, '', $5, 0, $6, $7
)
RETURNING
    id, task_type, queue_name, title, status, progress, stage, params, result,
    error_code, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at;

-- name: SetTaskRiverJobID :exec
UPDATE async_tasks
SET river_job_id = $2,
    updated_at = NOW()
WHERE id = $1;

-- name: GetTaskByID :one
SELECT
    id, task_type, queue_name, title, status, progress, stage, params, result,
    error_code, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at
FROM async_tasks
WHERE id = $1;

-- name: MarkTaskRunning :one
UPDATE async_tasks
SET status = 'running',
    attempt = $2,
    error_code = NULL,
    started_at = COALESCE(started_at, NOW()),
    updated_at = NOW()
WHERE id = $1
  AND river_job_id = sqlc.arg(job_id)::bigint
  AND status IN ('pending', 'running')
  AND cancel_requested_at IS NULL
RETURNING
    id, task_type, queue_name, title, status, progress, stage, params, result,
    error_code, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at;

-- name: UpdateTaskProgress :one
UPDATE async_tasks
SET progress = $2,
    stage = $3,
    updated_at = NOW()
WHERE id = $1
  AND river_job_id = sqlc.arg(job_id)::bigint
  AND status = 'running'
RETURNING
    id, task_type, queue_name, title, status, progress, stage, params, result,
    error_code, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at;

-- name: MarkTaskSucceeded :one
UPDATE async_tasks
SET status = 'succeeded',
    progress = 100,
    stage = $2,
    result = $3,
    error_code = NULL,
    artifact_name = $4,
    artifact_key = $5,
    artifact_mime = $6,
    artifact_size = $7,
    artifact_expires_at = $8,
    finished_at = NOW(),
    updated_at = NOW()
WHERE id = $1
  AND river_job_id = sqlc.arg(job_id)::bigint
  AND status IN ('pending', 'running')
  AND cancel_requested_at IS NULL
RETURNING
    id, task_type, queue_name, title, status, progress, stage, params, result,
    error_code, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at;

-- name: MarkTaskRetryPending :one
UPDATE async_tasks
SET status = 'pending',
    error_code = $2,
    attempt = $3,
    updated_at = NOW()
WHERE id = $1
  AND river_job_id = sqlc.arg(job_id)::bigint
  AND status IN ('pending', 'running')
  AND cancel_requested_at IS NULL
RETURNING
    id, task_type, queue_name, title, status, progress, stage, params, result,
    error_code, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at;

-- name: MarkTaskFailed :one
UPDATE async_tasks
SET status = CASE WHEN cancel_requested_at IS NULL THEN 'failed' ELSE 'cancelled' END,
    error_code = CASE WHEN cancel_requested_at IS NULL THEN $2 ELSE 'TASK_CANCELLED' END,
    attempt = $3,
    finished_at = NOW(),
    updated_at = NOW()
WHERE id = $1
  AND river_job_id = sqlc.arg(job_id)::bigint
  AND status IN ('pending', 'running')
RETURNING
    id, task_type, queue_name, title, status, progress, stage, params, result,
    error_code, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at;

-- name: MarkTaskCancelled :one
UPDATE async_tasks
SET status = 'cancelled',
    error_code = $2,
    cancel_requested_at = COALESCE(cancel_requested_at, NOW()),
    finished_at = NOW(),
    updated_at = NOW()
WHERE id = $1
  AND river_job_id = sqlc.arg(job_id)::bigint
  AND status IN ('pending', 'running')
RETURNING
    id, task_type, queue_name, title, status, progress, stage, params, result,
    error_code, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at;

-- name: ReconcileTerminalJobs :many
WITH terminal_jobs AS (
    SELECT t.id, t.river_job_id, COALESCE(j.attempt::int, t.attempt) AS attempt,
           COALESCE(j.state = 'cancelled', FALSE) OR t.cancel_requested_at IS NOT NULL AS cancelled
    FROM async_tasks t
    LEFT JOIN river_job j ON j.id = t.river_job_id
    WHERE t.status IN ('pending', 'running')
      AND t.river_job_id IS NOT NULL
      AND (j.id IS NULL OR j.state IN ('cancelled', 'completed', 'discarded'))
    ORDER BY t.created_at, t.id
    LIMIT sqlc.arg(batch_limit)::int
    FOR UPDATE OF t SKIP LOCKED
)
UPDATE async_tasks t
SET status = CASE WHEN j.cancelled THEN 'cancelled' ELSE 'failed' END,
    error_code = CASE WHEN j.cancelled THEN 'TASK_CANCELLED' ELSE 'TASK_EXECUTION_FAILED' END,
    attempt = j.attempt,
    cancel_requested_at = CASE WHEN j.cancelled THEN COALESCE(t.cancel_requested_at, NOW()) ELSE NULL END,
    finished_at = NOW(),
    updated_at = NOW()
FROM terminal_jobs j
WHERE t.id = j.id AND t.river_job_id = j.river_job_id
RETURNING
    t.id, t.task_type, t.queue_name, t.title, t.status, t.progress, t.stage, t.params, t.result,
    t.error_code, t.attempt, t.max_attempts, t.river_job_id,
    t.artifact_name, t.artifact_key, t.artifact_mime, t.artifact_size, t.artifact_expires_at,
    t.created_by, t.cancel_requested_at, t.started_at, t.finished_at, t.created_at, t.updated_at;

-- name: RequestCancelTask :one
UPDATE async_tasks
SET cancel_requested_at = COALESCE(cancel_requested_at, NOW()),
    status = CASE WHEN status = 'pending' THEN 'cancelled' ELSE status END,
    error_code = CASE WHEN status = 'pending' THEN 'TASK_CANCELLED' ELSE error_code END,
    finished_at = CASE WHEN status = 'pending' THEN NOW() ELSE finished_at END,
    updated_at = NOW()
WHERE id = $1
  AND status IN ('pending', 'running')
RETURNING
    id, task_type, queue_name, title, status, progress, stage, params, result,
    error_code, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at;

-- name: ReserveTaskArtifact :execrows
UPDATE async_tasks
SET artifact_key = $2,
    artifact_name = NULL,
    artifact_mime = NULL,
    artifact_size = NULL,
    artifact_expires_at = NULL,
    updated_at = NOW()
WHERE id = $1
  AND river_job_id = sqlc.arg(job_id)::bigint
  AND status = 'running'
  AND cancel_requested_at IS NULL
  AND (artifact_key IS NULL OR artifact_key = $2);

-- name: ResetTaskForRetry :one
UPDATE async_tasks
SET status = 'pending',
    progress = 0,
    stage = '',
    result = NULL,
    error_code = NULL,
    attempt = 0,
    max_attempts = $2,
    queue_name = $3,
    river_job_id = NULL,
    artifact_name = NULL,
    artifact_mime = NULL,
    artifact_size = NULL,
    artifact_expires_at = NULL,
    cancel_requested_at = NULL,
    started_at = NULL,
    finished_at = NULL,
    updated_at = NOW()
WHERE id = $1
  AND status IN ('failed', 'cancelled')
RETURNING
    id, task_type, queue_name, title, status, progress, stage, params, result,
    error_code, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at;

-- name: ListExpiredArtifacts :many
SELECT id, artifact_key, status IN ('failed', 'cancelled') AS is_terminal
FROM async_tasks
WHERE artifact_key IS NOT NULL
  AND (
    (status = 'succeeded' AND artifact_expires_at IS NOT NULL AND artifact_expires_at < sqlc.arg(cutoff)::timestamptz)
    OR (status IN ('failed', 'cancelled') AND updated_at <= sqlc.arg(cutoff)::timestamptz - interval '24 hours')
  )
ORDER BY CASE WHEN status = 'succeeded' THEN artifact_expires_at ELSE updated_at END ASC
LIMIT sqlc.arg(batch_limit)::int;

-- name: ClearExpiredArtifact :exec
UPDATE async_tasks
SET artifact_key = NULL,
    updated_at = NOW()
WHERE id = $1
  AND artifact_key = $2
  AND status = 'succeeded';

-- name: GetTerminalArtifactForCleanup :one
SELECT status, artifact_key
FROM async_tasks
WHERE id = $1
  AND status IN ('failed', 'cancelled')
  AND updated_at <= sqlc.arg(cutoff)::timestamptz
FOR UPDATE;

-- name: ClearTerminalArtifact :execrows
UPDATE async_tasks
SET artifact_key = NULL,
    updated_at = NOW()
WHERE id = $1
  AND artifact_key = $2
  AND status IN ('failed', 'cancelled')
  AND updated_at <= sqlc.arg(cutoff)::timestamptz;
