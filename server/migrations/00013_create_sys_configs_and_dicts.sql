-- +goose Up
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

-- +goose Down
DROP TABLE IF EXISTS dict_items;
DROP TABLE IF EXISTS dict_types;
DROP TABLE IF EXISTS sys_configs;
