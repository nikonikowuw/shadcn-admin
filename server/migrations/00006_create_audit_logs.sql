-- +goose Up
CREATE TABLE operation_logs (
  id UUID PRIMARY KEY,
  request_id TEXT NOT NULL DEFAULT '',
  user_id UUID REFERENCES users (id) ON DELETE SET NULL,
  user_role TEXT NOT NULL DEFAULT '',
  module TEXT NOT NULL DEFAULT '',
  action TEXT NOT NULL,
  method TEXT NOT NULL,
  path TEXT NOT NULL,
  query TEXT NOT NULL DEFAULT '',
  status_code INT NOT NULL,
  latency_ms BIGINT NOT NULL DEFAULT 0,
  client_ip TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT '',
  request_body TEXT NOT NULL DEFAULT '',
  error_message TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_operation_logs_created_at ON operation_logs (created_at DESC);
CREATE INDEX idx_operation_logs_user_id ON operation_logs (user_id, created_at DESC);
CREATE INDEX idx_operation_logs_module ON operation_logs (module, created_at DESC);
CREATE INDEX idx_operation_logs_status_code ON operation_logs (status_code, created_at DESC);

CREATE TABLE login_logs (
  id UUID PRIMARY KEY,
  request_id TEXT NOT NULL DEFAULT '',
  user_id UUID REFERENCES users (id) ON DELETE SET NULL,
  email TEXT NOT NULL DEFAULT '',
  event TEXT NOT NULL CHECK (event IN ('login', 'logout', 'register', 'setup', 'refresh_failed')),
  status TEXT NOT NULL CHECK (status IN ('success', 'failed')),
  client_ip TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT '',
  fail_reason TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_login_logs_created_at ON login_logs (created_at DESC);
CREATE INDEX idx_login_logs_email ON login_logs (lower(email), created_at DESC);
CREATE INDEX idx_login_logs_status ON login_logs (status, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS login_logs;
DROP TABLE IF EXISTS operation_logs;
