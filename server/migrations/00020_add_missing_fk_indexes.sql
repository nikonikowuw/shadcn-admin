-- +goose NO TRANSACTION
-- +goose Up
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_login_logs_user_id
  ON login_logs (user_id)
  WHERE user_id IS NOT NULL;

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_announcements_created_by
  ON announcements (created_by)
  WHERE created_by IS NOT NULL;

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_announcements_updated_by
  ON announcements (updated_by)
  WHERE updated_by IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS idx_announcements_updated_by;
DROP INDEX CONCURRENTLY IF EXISTS idx_announcements_created_by;
DROP INDEX CONCURRENTLY IF EXISTS idx_login_logs_user_id;
