-- +goose Up
CREATE TABLE system_setup_state (
  singleton_id BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton_id = TRUE),
  completed BOOLEAN NOT NULL DEFAULT FALSE
);

INSERT INTO system_setup_state (singleton_id, completed) VALUES (TRUE, FALSE);
UPDATE system_setup_state
SET completed = TRUE
WHERE EXISTS (
  SELECT 1
  FROM user_roles ur
  INNER JOIN roles r ON r.id = ur.role_id
  WHERE lower(r.code) = 'super_admin'
);

CREATE TABLE authz_cache_state (
  singleton_id BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton_id = TRUE),
  version BIGINT NOT NULL DEFAULT 0
);

INSERT INTO authz_cache_state (singleton_id, version) VALUES (TRUE, 0);

CREATE TABLE auth_login_guard (
  key_hash TEXT PRIMARY KEY CHECK (key_hash ~ '^[0-9a-f]{64}$'),
  failure_count INT NOT NULL DEFAULT 0 CHECK (failure_count >= 0),
  locked_until TIMESTAMPTZ,
  last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_auth_login_guard_last_seen_at ON auth_login_guard (last_seen_at);

-- +goose Down
DROP INDEX IF EXISTS idx_auth_login_guard_last_seen_at;
DROP TABLE IF EXISTS auth_login_guard;
DROP TABLE IF EXISTS authz_cache_state;
DROP TABLE IF EXISTS system_setup_state;
