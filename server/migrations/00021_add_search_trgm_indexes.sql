-- +goose NO TRANSACTION
-- +goose Up
-- Accelerate leading-wildcard ILIKE search clauses across admin list tables.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_users_search_trgm
  ON users USING GIN (email gin_trgm_ops, display_name gin_trgm_ops);

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_stored_files_original_name_trgm
  ON stored_files USING GIN (original_name gin_trgm_ops)
  WHERE deleted_at IS NULL;

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_announcements_search_trgm
  ON announcements USING GIN (title gin_trgm_ops, content gin_trgm_ops);

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_async_tasks_search_trgm
  ON async_tasks USING GIN (title gin_trgm_ops, task_type gin_trgm_ops);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS idx_async_tasks_search_trgm;
DROP INDEX CONCURRENTLY IF EXISTS idx_announcements_search_trgm;
DROP INDEX CONCURRENTLY IF EXISTS idx_stored_files_original_name_trgm;
DROP INDEX CONCURRENTLY IF EXISTS idx_users_search_trgm;
