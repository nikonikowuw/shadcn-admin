-- +goose Up
-- System permissions are seeded by the application and must not be deleted or disabled.
ALTER TABLE permissions
  ADD COLUMN is_system BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE permissions
  DROP COLUMN IF EXISTS is_system;
