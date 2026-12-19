-- +goose Up
CREATE TABLE stored_files (
  id UUID PRIMARY KEY,
  storage_driver TEXT NOT NULL DEFAULT 'local',
  storage_key TEXT NOT NULL,
  category TEXT NOT NULL CHECK (category IN ('avatar', 'import', 'export', 'attachment')),
  original_name TEXT NOT NULL,
  ext TEXT NOT NULL DEFAULT '',
  mime_type TEXT NOT NULL,
  size_bytes BIGINT NOT NULL CHECK (size_bytes >= 0),
  sha256 TEXT NOT NULL,
  visibility TEXT NOT NULL DEFAULT 'private' CHECK (visibility IN ('private', 'authenticated')),
  biz_type TEXT NOT NULL DEFAULT '',
  biz_id TEXT NOT NULL DEFAULT '',
  uploaded_by UUID REFERENCES users (id) ON DELETE SET NULL,
  expires_at TIMESTAMPTZ,
  deleted_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX stored_files_storage_key_uq ON stored_files (storage_key);
CREATE INDEX stored_files_uploaded_by_created_idx ON stored_files (uploaded_by, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX stored_files_category_created_idx ON stored_files (category, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX stored_files_biz_idx ON stored_files (biz_type, biz_id) WHERE biz_type <> '' AND deleted_at IS NULL;
CREATE INDEX stored_files_gc_idx ON stored_files (deleted_at, expires_at) WHERE deleted_at IS NOT NULL OR expires_at IS NOT NULL;

ALTER TABLE users
  ADD COLUMN avatar_file_id UUID REFERENCES stored_files (id) ON DELETE SET NULL;

CREATE INDEX users_avatar_file_id_idx ON users (avatar_file_id) WHERE avatar_file_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS users_avatar_file_id_idx;
ALTER TABLE users DROP COLUMN IF EXISTS avatar_file_id;
DROP TABLE IF EXISTS stored_files;
