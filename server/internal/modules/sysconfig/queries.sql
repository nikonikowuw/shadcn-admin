-- name: ListConfigs :many
SELECT
  id,
  config_key,
  config_value,
  value_type,
  group_name,
  description,
  is_public,
  is_system,
  created_at,
  updated_at
FROM sys_configs
WHERE (sqlc.arg('group_name')::text = '' OR group_name = sqlc.arg('group_name')::text)
  AND (
    sqlc.arg('search')::text = ''
    OR config_key ILIKE '%' || sqlc.arg('search')::text || '%' ESCAPE '\'
    OR description ILIKE '%' || sqlc.arg('search')::text || '%' ESCAPE '\'
  )
ORDER BY group_name ASC, config_key ASC;

-- name: ListConfigGroups :many
SELECT DISTINCT group_name
FROM sys_configs
ORDER BY group_name ASC;

-- name: ListPublicConfigs :many
SELECT
  config_key,
  config_value,
  value_type
FROM sys_configs
WHERE is_public = TRUE
ORDER BY config_key ASC;

-- name: GetConfigByID :one
SELECT
  id,
  config_key,
  config_value,
  value_type,
  group_name,
  description,
  is_public,
  is_system,
  created_at,
  updated_at
FROM sys_configs
WHERE id = $1;

-- name: GetConfigByKey :one
SELECT
  id,
  config_key,
  config_value,
  value_type,
  group_name,
  description,
  is_public,
  is_system,
  created_at,
  updated_at
FROM sys_configs
WHERE lower(config_key) = lower($1);

-- name: CreateConfig :one
INSERT INTO sys_configs (
  id,
  config_key,
  config_value,
  value_type,
  group_name,
  description,
  is_public,
  is_system
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, FALSE
)
RETURNING
  id,
  config_key,
  config_value,
  value_type,
  group_name,
  description,
  is_public,
  is_system,
  created_at,
  updated_at;

-- name: UpdateConfig :one
UPDATE sys_configs
SET
  config_value = $2,
  value_type = $3,
  group_name = $4,
  description = $5,
  is_public = $6,
  updated_at = NOW()
WHERE id = $1
  AND (is_system = FALSE OR value_type = $3)
RETURNING
  id,
  config_key,
  config_value,
  value_type,
  group_name,
  description,
  is_public,
  is_system,
  created_at,
  updated_at;

-- name: DeleteConfig :execrows
DELETE FROM sys_configs
WHERE id = $1
  AND is_system = FALSE;

-- name: ListDictTypes :many
SELECT
  t.id,
  t.code,
  t.name,
  t.description,
  t.is_system,
  t.status,
  t.created_at,
  t.updated_at,
  COUNT(i.id)::bigint AS item_count
FROM dict_types t
LEFT JOIN dict_items i ON i.type_id = t.id
WHERE (sqlc.arg('status')::text = '' OR t.status = sqlc.arg('status')::text)
  AND (
    sqlc.arg('search')::text = ''
    OR t.code ILIKE '%' || sqlc.arg('search')::text || '%' ESCAPE '\'
    OR t.name ILIKE '%' || sqlc.arg('search')::text || '%' ESCAPE '\'
  )
GROUP BY t.id
ORDER BY t.is_system DESC, t.code ASC;

-- name: GetDictTypeByID :one
SELECT
  id,
  code,
  name,
  description,
  is_system,
  status,
  created_at,
  updated_at
FROM dict_types
WHERE id = $1;

-- name: GetDictTypeByCode :one
SELECT
  id,
  code,
  name,
  description,
  is_system,
  status,
  created_at,
  updated_at
FROM dict_types
WHERE lower(code) = lower($1);

-- name: CreateDictType :one
INSERT INTO dict_types (
  id,
  code,
  name,
  description,
  is_system,
  status
) VALUES (
  $1, $2, $3, $4, FALSE, $5
)
RETURNING
  id,
  code,
  name,
  description,
  is_system,
  status,
  created_at,
  updated_at;

-- name: UpdateDictType :one
UPDATE dict_types AS dt
SET
  name = $2,
  description = $3,
  status = $4,
  updated_at = NOW()
WHERE dt.id = $1
  AND (dt.is_system = FALSE OR $4 = 'active')
RETURNING
  dt.id,
  dt.code,
  dt.name,
  dt.description,
  dt.is_system,
  dt.status,
  dt.created_at,
  dt.updated_at,
  (SELECT COUNT(*) FROM dict_items di WHERE di.type_id = dt.id)::bigint AS item_count;

-- name: DeleteDictType :execrows
DELETE FROM dict_types
WHERE id = $1
  AND is_system = FALSE;

-- name: ListDictItemsByType :many
SELECT
  id,
  type_id,
  label,
  value,
  color,
  sort_order,
  is_system,
  status,
  remark,
  created_at,
  updated_at
FROM dict_items
WHERE type_id = $1
ORDER BY sort_order ASC, value ASC;

-- name: ListActiveDictItemsByTypeCode :many
SELECT
  i.id,
  i.type_id,
  i.label,
  i.value,
  i.color,
  i.sort_order,
  i.is_system,
  i.status,
  i.remark,
  i.created_at,
  i.updated_at
FROM dict_items i
INNER JOIN dict_types t ON t.id = i.type_id
WHERE lower(t.code) = lower($1)
  AND t.status = 'active'
  AND i.status = 'active'
ORDER BY i.sort_order ASC, i.value ASC;

-- name: GetDictItemByID :one
SELECT
  id,
  type_id,
  label,
  value,
  color,
  sort_order,
  is_system,
  status,
  remark,
  created_at,
  updated_at
FROM dict_items
WHERE id = $1;

-- name: CreateDictItem :one
INSERT INTO dict_items (
  id,
  type_id,
  label,
  value,
  color,
  sort_order,
  is_system,
  status,
  remark
) VALUES (
  $1, $2, $3, $4, $5, $6, FALSE, $7, $8
)
RETURNING
  id,
  type_id,
  label,
  value,
  color,
  sort_order,
  is_system,
  status,
  remark,
  created_at,
  updated_at;

-- name: UpdateDictItem :one
UPDATE dict_items
SET
  label = $2,
  value = $3,
  color = $4,
  sort_order = $5,
  status = $6,
  remark = $7,
  updated_at = NOW()
WHERE id = $1
  AND (is_system = FALSE OR (value = $3 AND $6 = 'active'))
RETURNING
  id,
  type_id,
  label,
  value,
  color,
  sort_order,
  is_system,
  status,
  remark,
  created_at,
  updated_at;

-- name: DeleteDictItem :execrows
DELETE FROM dict_items
WHERE id = $1
  AND is_system = FALSE;
