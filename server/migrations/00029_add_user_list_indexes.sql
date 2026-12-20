-- +goose NO TRANSACTION
-- +goose Up
-- Default and status-filtered user list queries sort by (created_at DESC, id DESC).
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_users_created_id
  ON users (created_at DESC, id DESC);

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_users_status_created_id
  ON users (status, created_at DESC, id DESC);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS idx_users_status_created_id;
DROP INDEX CONCURRENTLY IF EXISTS idx_users_created_id;
