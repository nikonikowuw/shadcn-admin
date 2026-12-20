-- +goose NO TRANSACTION
-- +goose Up
-- rate_limit_buckets.updated_at changes on every request; a B-Tree index on it
-- disables HOT updates on the hottest table. Bucket count is bounded by clients
-- active within the cleanup window, so the periodic cleanup can scan the table.
DROP INDEX CONCURRENTLY IF EXISTS idx_rate_limit_buckets_updated_at;

-- Leave free space in each page so per-request UPSERTs stay HOT (applies to new pages).
ALTER TABLE rate_limit_buckets SET (fillfactor = 70);

-- stored_files_biz_idx has no reader: no query filters on biz_type/biz_id.
DROP INDEX CONCURRENTLY IF EXISTS stored_files_biz_idx;

-- Global admin file list: WHERE deleted_at IS NULL ORDER BY created_at DESC, id DESC.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_stored_files_active_created_id
  ON stored_files (created_at DESC, id DESC)
  WHERE deleted_at IS NULL;

-- Global task list without created_by filter: ORDER BY created_at DESC, id DESC.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_async_tasks_created_id
  ON async_tasks (created_at DESC, id DESC);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS idx_async_tasks_created_id;
DROP INDEX CONCURRENTLY IF EXISTS idx_stored_files_active_created_id;

CREATE INDEX CONCURRENTLY IF NOT EXISTS stored_files_biz_idx
  ON stored_files (biz_type, biz_id)
  WHERE biz_type <> '' AND deleted_at IS NULL;

ALTER TABLE rate_limit_buckets RESET (fillfactor);

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_rate_limit_buckets_updated_at
  ON rate_limit_buckets (updated_at);
