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
    error_code, error_details, attempt, max_attempts, river_job_id,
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
    error_code, error_details, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at
FROM async_tasks
WHERE id = $1;

-- name: MarkTaskRunning :one
UPDATE async_tasks
SET status = 'running',
    attempt = $2,
    error_code = NULL,
    error_details = NULL,
    started_at = COALESCE(started_at, NOW()),
    updated_at = NOW()
WHERE id = $1
  AND status IN ('pending', 'running')
  AND cancel_requested_at IS NULL
RETURNING
    id, task_type, queue_name, title, status, progress, stage, params, result,
    error_code, error_details, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at;

-- name: UpdateTaskProgress :one
UPDATE async_tasks
SET progress = $2,
    stage = $3,
    updated_at = NOW()
WHERE id = $1
  AND status = 'running'
RETURNING
    id, task_type, queue_name, title, status, progress, stage, params, result,
    error_code, error_details, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at;

-- name: MarkTaskSucceeded :one
UPDATE async_tasks
SET status = 'succeeded',
    progress = 100,
    stage = $2,
    result = $3,
    error_code = NULL,
    error_details = NULL,
    artifact_name = $4,
    artifact_key = $5,
    artifact_mime = $6,
    artifact_size = $7,
    artifact_expires_at = $8,
    finished_at = NOW(),
    updated_at = NOW()
WHERE id = $1
  AND status IN ('pending', 'running')
  AND cancel_requested_at IS NULL
RETURNING
    id, task_type, queue_name, title, status, progress, stage, params, result,
    error_code, error_details, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at;

-- name: MarkTaskRetryPending :one
UPDATE async_tasks
SET status = 'pending',
    error_code = $2,
    attempt = $3,
    updated_at = NOW()
WHERE id = $1
  AND status IN ('pending', 'running')
  AND cancel_requested_at IS NULL
RETURNING
    id, task_type, queue_name, title, status, progress, stage, params, result,
    error_code, error_details, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at;

-- name: MarkTaskFailed :one
UPDATE async_tasks
SET status = 'failed',
    error_code = $2,
    attempt = $3,
    finished_at = NOW(),
    updated_at = NOW()
WHERE id = $1
  AND status IN ('pending', 'running')
RETURNING
    id, task_type, queue_name, title, status, progress, stage, params, result,
    error_code, error_details, attempt, max_attempts, river_job_id,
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
  AND status IN ('pending', 'running')
RETURNING
    id, task_type, queue_name, title, status, progress, stage, params, result,
    error_code, error_details, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at;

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
    error_code, error_details, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at;

-- name: ResetTaskForRetry :one
UPDATE async_tasks
SET status = 'pending',
    progress = 0,
    stage = '',
    result = NULL,
    error_code = NULL,
    error_details = NULL,
    attempt = 0,
    max_attempts = $2,
    queue_name = $3,
    river_job_id = NULL,
    artifact_name = NULL,
    artifact_key = NULL,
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
    error_code, error_details, attempt, max_attempts, river_job_id,
    artifact_name, artifact_key, artifact_mime, artifact_size, artifact_expires_at,
    created_by, cancel_requested_at, started_at, finished_at, created_at, updated_at;

-- name: ListExpiredArtifacts :many
SELECT id, artifact_key
FROM async_tasks
WHERE artifact_key IS NOT NULL
  AND artifact_expires_at IS NOT NULL
  AND artifact_expires_at < $1
ORDER BY artifact_expires_at ASC
LIMIT $2;

-- name: ClearExpiredArtifact :exec
UPDATE async_tasks
SET artifact_key = NULL,
    updated_at = NOW()
WHERE id = $1
  AND artifact_key = $2;
