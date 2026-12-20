-- +goose Up
CREATE TABLE oauth_providers (
  provider_key TEXT PRIMARY KEY,
  type TEXT NOT NULL CHECK (type IN ('github', 'oidc')),
  display_name TEXT NOT NULL,
  enabled BOOLEAN NOT NULL DEFAULT FALSE,
  client_id TEXT NOT NULL DEFAULT '',
  client_secret_ciphertext TEXT NOT NULL DEFAULT '',
  secret_hint TEXT NOT NULL DEFAULT '',
  issuer_url TEXT NOT NULL DEFAULT '',
  redirect_url TEXT NOT NULL DEFAULT '',
  scopes TEXT[] NOT NULL DEFAULT '{}',
  sort_order INT NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT oauth_providers_key_chk CHECK (provider_key ~ '^[a-z0-9][a-z0-9_-]{0,62}$')
);

-- +goose Down
DROP TABLE IF EXISTS oauth_providers;
