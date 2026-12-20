-- +goose Up
ALTER TABLE users
  ALTER COLUMN password_hash DROP NOT NULL;

CREATE TABLE user_identities (
  id UUID PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  provider TEXT NOT NULL,
  provider_user_id TEXT NOT NULL,
  email TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT user_identities_provider_lower_chk CHECK (provider = lower(provider) AND length(provider) > 0),
  CONSTRAINT user_identities_subject_nonempty_chk CHECK (length(provider_user_id) > 0),
  CONSTRAINT user_identities_email_lower_chk CHECK (email = lower(email))
);

CREATE UNIQUE INDEX user_identities_provider_uid_uq
  ON user_identities (provider, provider_user_id);
CREATE INDEX user_identities_user_id_idx
  ON user_identities (user_id);

-- +goose Down
DROP TABLE IF EXISTS user_identities;

-- Note: rolling back requires all users rows to have a non-null password_hash.
ALTER TABLE users
  ALTER COLUMN password_hash SET NOT NULL;
