-- +goose Up
CREATE INDEX idx_operation_logs_created_id ON operation_logs (created_at DESC, id DESC);
CREATE INDEX idx_login_logs_created_id ON login_logs (created_at DESC, id DESC);
CREATE INDEX idx_operation_logs_search_trgm ON operation_logs USING GIN (
  path gin_trgm_ops,
  request_id gin_trgm_ops,
  client_ip gin_trgm_ops,
  error_message gin_trgm_ops
);
CREATE INDEX idx_login_logs_search_trgm ON login_logs USING GIN (
  email gin_trgm_ops,
  client_ip gin_trgm_ops,
  request_id gin_trgm_ops,
  fail_reason gin_trgm_ops
);

-- +goose Down
DROP INDEX IF EXISTS idx_login_logs_search_trgm;
DROP INDEX IF EXISTS idx_operation_logs_search_trgm;
DROP INDEX IF EXISTS idx_login_logs_created_id;
DROP INDEX IF EXISTS idx_operation_logs_created_id;
