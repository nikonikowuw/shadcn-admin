-- +goose Up
ALTER TABLE api_keys
    ADD COLUMN key_suffix VARCHAR(8) NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE api_keys
    DROP COLUMN IF EXISTS key_suffix;
