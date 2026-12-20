-- +goose Up
-- Snapshot the actor email at write time: user_id is ON DELETE SET NULL, so the
-- operator identity would otherwise be lost once the user is deleted.
-- Constant default keeps ADD COLUMN metadata-only; historical rows are not backfilled.
ALTER TABLE operation_logs
  ADD COLUMN actor_email TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE operation_logs
  DROP COLUMN IF EXISTS actor_email;
