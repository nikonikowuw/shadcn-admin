-- +goose Up
CREATE UNIQUE INDEX uk_api_keys_user_active_name
  ON api_keys (user_id, lower(name))
  WHERE revoked_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS uk_api_keys_user_active_name;
