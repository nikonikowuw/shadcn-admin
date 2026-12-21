-- name: CreateRole :one
INSERT INTO roles (id, code, name, description, is_system, status)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, code, name, description, is_system, status, created_at, updated_at;

-- name: GetRoleByID :one
SELECT id, code, name, description, is_system, status, created_at, updated_at
FROM roles
WHERE id = $1;

-- name: LockRoleByID :one
SELECT id, is_system
FROM roles
WHERE id = $1
FOR UPDATE;

-- name: ListRoles :many
SELECT id, code, name, description, is_system, status, created_at, updated_at
FROM roles
ORDER BY is_system DESC, code ASC, id ASC
LIMIT 1000;

-- name: UpdateRole :one
UPDATE roles
SET name = $2,
    description = $3,
    status = $4,
    updated_at = NOW()
WHERE id = $1
RETURNING id, code, name, description, is_system, status, created_at, updated_at;

-- name: DeleteRole :execrows
DELETE FROM roles
WHERE id = $1 AND is_system = FALSE;

-- name: ListRolePermissionIDs :many
SELECT permission_id
FROM role_permissions
WHERE role_id = $1;

-- name: ListActivePermissionIDs :many
SELECT id
FROM permissions
WHERE status = 'active'
ORDER BY sort_order ASC;

-- name: DeleteRolePermissions :exec
DELETE FROM role_permissions
WHERE role_id = $1;

-- name: AddRolePermissions :exec
INSERT INTO role_permissions (role_id, permission_id)
SELECT @role_id, unnest(@permission_ids::uuid[])
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- name: ListPermissionCodesByIDs :many
SELECT code
FROM permissions
WHERE id = ANY(@permission_ids::uuid[]);
