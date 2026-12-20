-- +goose NO TRANSACTION
-- +goose Up
-- Support operation_logs slow-request sorting (latency_ms DESC, created_at DESC, id DESC)
-- and ascending scans (latency_ms ASC, created_at ASC, id ASC) via backward index scan.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_operation_logs_latency_created_id
  ON operation_logs (latency_ms DESC, created_at DESC, id DESC);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS idx_operation_logs_latency_created_id;
