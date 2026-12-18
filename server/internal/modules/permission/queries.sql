-- name: CreatePermission :one
INSERT INTO permissions (id, parent_id, code, name, type, path, icon, sort_order, status)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, parent_id, code, name, type, path, icon, sort_order, status, created_at, updated_at;

-- name: ListPermissions :many
SELECT id, parent_id, code, name, type, path, icon, sort_order, status, created_at, updated_at
FROM permissions
ORDER BY sort_order ASC, created_at ASC, id ASC;

-- name: ListPermissionsForUpdate :many
SELECT id, parent_id
FROM permissions
ORDER BY id ASC
FOR UPDATE;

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

-- name: DeletePermission :execrows
DELETE FROM permissions
WHERE id = $1;
