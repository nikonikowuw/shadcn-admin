-- +goose NO TRANSACTION
-- +goose Up
-- Remove exact duplicate index (key_hash already has UNIQUE constraint api_keys_key_hash_key).
DROP INDEX CONCURRENTLY IF EXISTS idx_api_keys_key_hash;

-- Remove leftmost-prefix redundant indexes covered by (created_at DESC, id DESC).
DROP INDEX CONCURRENTLY IF EXISTS idx_operation_logs_created_at;
DROP INDEX CONCURRENTLY IF EXISTS idx_login_logs_created_at;

-- Remove unused or mismatched indexes.
DROP INDEX CONCURRENTLY IF EXISTS idx_login_logs_email;
DROP INDEX CONCURRENTLY IF EXISTS idx_operation_logs_status_code;
DROP INDEX CONCURRENTLY IF EXISTS idx_announcements_created_at;

-- Partial index accelerating failed operation_logs filtering ordered by newest first.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_operation_logs_failed_created_id
  ON operation_logs (created_at DESC, id DESC)
  WHERE status_code >= 400;

-- Cover soft-deleted rows for stored_files.uploaded_by ON DELETE SET NULL FK checks.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_stored_files_uploaded_by_deleted
  ON stored_files (uploaded_by)
  WHERE uploaded_by IS NOT NULL AND deleted_at IS NOT NULL;

-- Support DeleteExpiredRefreshTokens revoked_at branch without sequential scans.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_refresh_tokens_revoked_at
  ON refresh_tokens (revoked_at)
  WHERE revoked_at IS NOT NULL;

-- Match ListStoredFilesForGC filter (storage_driver) and sort (COALESCE(deleted_at, expires_at)).
CREATE INDEX CONCURRENTLY IF NOT EXISTS stored_files_gc_driver_idx
  ON stored_files (storage_driver, (COALESCE(deleted_at, expires_at)))
  WHERE deleted_at IS NOT NULL OR expires_at IS NOT NULL;
DROP INDEX CONCURRENTLY IF EXISTS stored_files_gc_idx;

-- +goose Down
CREATE INDEX CONCURRENTLY IF NOT EXISTS stored_files_gc_idx
  ON stored_files (deleted_at, expires_at)
  WHERE deleted_at IS NOT NULL OR expires_at IS NOT NULL;
DROP INDEX CONCURRENTLY IF EXISTS stored_files_gc_driver_idx;

DROP INDEX CONCURRENTLY IF EXISTS idx_refresh_tokens_revoked_at;
DROP INDEX CONCURRENTLY IF EXISTS idx_stored_files_uploaded_by_deleted;
DROP INDEX CONCURRENTLY IF EXISTS idx_operation_logs_failed_created_id;

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_announcements_created_at
  ON announcements (created_at DESC);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_operation_logs_status_code
  ON operation_logs (status_code, created_at DESC);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_login_logs_email
  ON login_logs (lower(email), created_at DESC);

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_login_logs_created_at
  ON login_logs (created_at DESC);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_operation_logs_created_at
  ON operation_logs (created_at DESC);

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_api_keys_key_hash
  ON api_keys (key_hash);
