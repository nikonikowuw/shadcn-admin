-- +goose Up
-- Cover owner-scoped item listings ordered by newest first (created_at DESC, id DESC)
-- and admin/global listings across all owners without an extra sort step.
CREATE INDEX items_owner_created_id_idx ON items (owner_id, created_at DESC, id DESC);
CREATE INDEX items_created_id_idx ON items (created_at DESC, id DESC);

-- +goose Down
DROP INDEX IF EXISTS items_created_id_idx;
DROP INDEX IF EXISTS items_owner_created_id_idx;
