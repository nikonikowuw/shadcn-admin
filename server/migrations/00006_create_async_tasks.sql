-- +goose Up
-- Async task lifecycle metadata backed by River workers.
CREATE TABLE async_tasks (
  id UUID PRIMARY KEY,
  task_type TEXT NOT NULL,
  queue_name TEXT NOT NULL DEFAULT 'default',
  title TEXT NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('pending', 'running', 'succeeded', 'failed', 'cancelled')),
  progress SMALLINT NOT NULL DEFAULT 0 CHECK (progress BETWEEN 0 AND 100),
  stage TEXT NOT NULL DEFAULT '',
  params JSONB NOT NULL DEFAULT '{}'::jsonb,
  result JSONB,
  error_code TEXT,
  attempt INTEGER NOT NULL DEFAULT 0,
  max_attempts INTEGER NOT NULL DEFAULT 3,
  river_job_id BIGINT,
  artifact_name TEXT,
  artifact_key TEXT,
  artifact_mime TEXT,
  artifact_size BIGINT,
  artifact_expires_at TIMESTAMPTZ,
  created_by UUID REFERENCES users (id) ON DELETE SET NULL,
  cancel_requested_at TIMESTAMPTZ,
  started_at TIMESTAMPTZ,
  finished_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT async_tasks_attempts_chk CHECK (max_attempts > 0 AND attempt >= 0)
);

CREATE INDEX idx_async_tasks_created_by_created_at
  ON async_tasks (created_by, created_at DESC, id DESC);
CREATE INDEX idx_async_tasks_created_id
  ON async_tasks (created_at DESC, id DESC);
CREATE INDEX idx_async_tasks_status_created_at
  ON async_tasks (status, created_at DESC, id DESC)
  WHERE status IN ('pending', 'running');
CREATE UNIQUE INDEX idx_async_tasks_river_job_id
  ON async_tasks (river_job_id)
  WHERE river_job_id IS NOT NULL;
CREATE INDEX idx_async_tasks_artifact_expires_at
  ON async_tasks (artifact_expires_at)
  WHERE artifact_key IS NOT NULL;
CREATE INDEX idx_async_tasks_search_trgm
  ON async_tasks USING GIN (title gin_trgm_ops, task_type gin_trgm_ops);

-- +goose Down
DROP TABLE IF EXISTS async_tasks;
