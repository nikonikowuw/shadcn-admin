-- +goose Up
-- System configuration, dictionaries, file storage, notifications, and announcements.
CREATE TABLE sys_configs (
  id UUID PRIMARY KEY,
  config_key TEXT NOT NULL,
  config_value TEXT NOT NULL DEFAULT '',
  value_type TEXT NOT NULL DEFAULT 'string' CHECK (value_type IN ('string', 'number', 'boolean', 'json')),
  group_name TEXT NOT NULL DEFAULT 'general',
  description TEXT NOT NULL DEFAULT '',
  is_public BOOLEAN NOT NULL DEFAULT FALSE,
  is_system BOOLEAN NOT NULL DEFAULT FALSE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX uk_sys_configs_key ON sys_configs (lower(config_key));
CREATE INDEX idx_sys_configs_group ON sys_configs (group_name, config_key);

CREATE TABLE dict_types (
  id UUID PRIMARY KEY,
  code TEXT NOT NULL,
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  is_system BOOLEAN NOT NULL DEFAULT FALSE,
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX uk_dict_types_code ON dict_types (lower(code));

CREATE TABLE dict_items (
  id UUID PRIMARY KEY,
  type_id UUID NOT NULL REFERENCES dict_types (id) ON DELETE CASCADE,
  label TEXT NOT NULL,
  value TEXT NOT NULL,
  color TEXT NOT NULL DEFAULT '',
  sort_order INT NOT NULL DEFAULT 0,
  is_system BOOLEAN NOT NULL DEFAULT FALSE,
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
  remark TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX uk_dict_items_type_value ON dict_items (type_id, value);
CREATE INDEX idx_dict_items_type_sort ON dict_items (type_id, sort_order, value);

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
CREATE INDEX stored_files_uploaded_by_created_idx
  ON stored_files (uploaded_by, created_at DESC)
  WHERE deleted_at IS NULL;
CREATE INDEX idx_stored_files_uploaded_by_deleted
  ON stored_files (uploaded_by)
  WHERE uploaded_by IS NOT NULL AND deleted_at IS NOT NULL;
CREATE INDEX stored_files_category_created_idx
  ON stored_files (category, created_at DESC)
  WHERE deleted_at IS NULL;
CREATE INDEX idx_stored_files_active_created_id
  ON stored_files (created_at DESC, id DESC)
  WHERE deleted_at IS NULL;
CREATE INDEX idx_stored_files_original_name_trgm
  ON stored_files USING GIN (original_name gin_trgm_ops)
  WHERE deleted_at IS NULL;
CREATE INDEX stored_files_gc_driver_idx
  ON stored_files (storage_driver, (COALESCE(deleted_at, expires_at)))
  WHERE deleted_at IS NOT NULL OR expires_at IS NOT NULL;

ALTER TABLE users
  ADD COLUMN avatar_file_id UUID REFERENCES stored_files (id) ON DELETE SET NULL;

CREATE INDEX users_avatar_file_id_idx ON users (avatar_file_id) WHERE avatar_file_id IS NOT NULL;

CREATE TABLE notifications (
  id UUID PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  category TEXT NOT NULL CHECK (category IN ('task', 'security', 'system')),
  severity TEXT NOT NULL DEFAULT 'info' CHECK (severity IN ('info', 'warning', 'critical')),
  title_key TEXT NOT NULL,
  body_key TEXT NOT NULL,
  params JSONB NOT NULL DEFAULT '{}'::jsonb,
  action_url TEXT NOT NULL DEFAULT '',
  read_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_notifications_user_created ON notifications (user_id, created_at DESC);
CREATE INDEX idx_notifications_user_unread ON notifications (user_id, created_at DESC) WHERE read_at IS NULL;
CREATE INDEX idx_notifications_created_at ON notifications (created_at);

CREATE TABLE announcements (
  id UUID PRIMARY KEY,
  title TEXT NOT NULL,
  content TEXT NOT NULL,
  severity TEXT NOT NULL DEFAULT 'info' CHECK (severity IN ('info', 'warning', 'critical')),
  status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'archived')),
  pinned BOOLEAN NOT NULL DEFAULT FALSE,
  starts_at TIMESTAMPTZ,
  expires_at TIMESTAMPTZ,
  created_by UUID REFERENCES users (id) ON DELETE SET NULL,
  updated_by UUID REFERENCES users (id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CHECK (expires_at IS NULL OR starts_at IS NULL OR expires_at > starts_at)
);

CREATE INDEX idx_announcements_active_window
  ON announcements (pinned DESC, created_at DESC)
  WHERE status = 'published';
CREATE INDEX idx_announcements_created_by ON announcements (created_by) WHERE created_by IS NOT NULL;
CREATE INDEX idx_announcements_updated_by ON announcements (updated_by) WHERE updated_by IS NOT NULL;
CREATE INDEX idx_announcements_search_trgm
  ON announcements USING GIN (title gin_trgm_ops, content gin_trgm_ops);

CREATE TABLE announcement_reads (
  announcement_id UUID NOT NULL REFERENCES announcements (id) ON DELETE CASCADE,
  user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  read_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (announcement_id, user_id)
);

CREATE INDEX idx_announcement_reads_user ON announcement_reads (user_id, read_at DESC);

-- +goose Down
DROP TABLE IF EXISTS announcement_reads;
DROP TABLE IF EXISTS announcements;
DROP TABLE IF EXISTS notifications;
DROP INDEX IF EXISTS users_avatar_file_id_idx;
ALTER TABLE users DROP COLUMN IF EXISTS avatar_file_id;
DROP TABLE IF EXISTS stored_files;
DROP TABLE IF EXISTS dict_items;
DROP TABLE IF EXISTS dict_types;
DROP TABLE IF EXISTS sys_configs;
