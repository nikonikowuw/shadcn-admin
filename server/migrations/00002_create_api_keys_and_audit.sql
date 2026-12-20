-- +goose Up
-- Personal API keys and security/operation audit logs.
CREATE TABLE api_keys (
  id UUID PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  name VARCHAR(100) NOT NULL,
  key_prefix VARCHAR(24) NOT NULL,
  key_hash TEXT NOT NULL UNIQUE,
  scopes TEXT[] NOT NULL DEFAULT '{}',
  expires_at TIMESTAMPTZ,
  last_used_at TIMESTAMPTZ,
  revoked_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  key_suffix VARCHAR(8) NOT NULL DEFAULT '',
  CONSTRAINT api_keys_expires_after_created_chk CHECK (expires_at IS NULL OR expires_at > created_at)
);

CREATE INDEX idx_api_keys_user_id ON api_keys (user_id);
CREATE UNIQUE INDEX uk_api_keys_user_active_name
  ON api_keys (user_id, lower(name))
  WHERE revoked_at IS NULL;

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
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  actor_email TEXT NOT NULL DEFAULT ''
);

CREATE INDEX idx_operation_logs_created_id ON operation_logs (created_at DESC, id DESC);
CREATE INDEX idx_operation_logs_user_id ON operation_logs (user_id, created_at DESC);
CREATE INDEX idx_operation_logs_module ON operation_logs (module, created_at DESC);
CREATE INDEX idx_operation_logs_failed_created_id
  ON operation_logs (created_at DESC, id DESC)
  WHERE status_code >= 400;
CREATE INDEX idx_operation_logs_latency_created_id
  ON operation_logs (latency_ms DESC, created_at DESC, id DESC);
CREATE INDEX idx_operation_logs_search_trgm ON operation_logs USING GIN (
  path gin_trgm_ops,
  request_id gin_trgm_ops,
  client_ip gin_trgm_ops,
  error_message gin_trgm_ops
);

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

CREATE INDEX idx_login_logs_created_id ON login_logs (created_at DESC, id DESC);
CREATE INDEX idx_login_logs_status ON login_logs (status, created_at DESC);
CREATE INDEX idx_login_logs_user_id ON login_logs (user_id) WHERE user_id IS NOT NULL;
CREATE INDEX idx_login_logs_search_trgm ON login_logs USING GIN (
  email gin_trgm_ops,
  client_ip gin_trgm_ops,
  request_id gin_trgm_ops,
  fail_reason gin_trgm_ops
);

-- +goose Down
DROP TABLE IF EXISTS login_logs;
DROP TABLE IF EXISTS operation_logs;
DROP TABLE IF EXISTS api_keys;
