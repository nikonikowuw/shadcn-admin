-- +goose Up
CREATE TABLE items (
  id UUID PRIMARY KEY,
  owner_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  title TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'active', 'archived')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX items_owner_status_created_idx ON items (owner_id, status, created_at DESC, id DESC);
CREATE INDEX items_title_trgm_idx ON items USING GIN (title gin_trgm_ops);

-- +goose Down
DROP TABLE IF EXISTS items;
