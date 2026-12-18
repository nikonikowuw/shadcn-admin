-- name: CreatePermission :one
INSERT INTO permissions (id, parent_id, code, name, type, path, icon, sort_order, status)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, parent_id, code, name, type, path, icon, sort_order, status, created_at, updated_at;

-- name: GetPermissionByID :one
SELECT id, parent_id, code, name, type, path, icon, sort_order, status, created_at, updated_at
FROM permissions
WHERE id = $1;

-- name: GetPermissionByCode :one
SELECT id, parent_id, code, name, type, path, icon, sort_order, status, created_at, updated_at
FROM permissions
WHERE lower(code) = lower($1);

-- name: ListPermissions :many
SELECT id, parent_id, code, name, type, path, icon, sort_order, status, created_at, updated_at
FROM permissions
ORDER BY sort_order ASC, created_at ASC;

-- name: UpdatePermission :one
UPDATE permissions
SET parent_id = $2,
    name = $3,
    type = $4,
    path = $5,
    icon = $6,
    sort_order = $7,
    status = $8,
    updated_at = NOW()
WHERE id = $1
RETURNING id, parent_id, code, name, type, path, icon, sort_order, status, created_at, updated_at;

-- name: CountChildPermissions :one
SELECT COUNT(*) AS count
FROM permissions
WHERE parent_id = $1;

-- name: DeletePermission :execrows
DELETE FROM permissions
WHERE id = $1;
