-- name: CreateRole :one
INSERT INTO roles (id, code, name, description, is_system, status)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, code, name, description, is_system, status, created_at, updated_at;

-- name: GetRoleByID :one
SELECT id, code, name, description, is_system, status, created_at, updated_at
FROM roles
WHERE id = $1;

-- name: GetRoleByCode :one
SELECT id, code, name, description, is_system, status, created_at, updated_at
FROM roles
WHERE lower(code) = lower($1);

-- name: ListRoles :many
SELECT id, code, name, description, is_system, status, created_at, updated_at
FROM roles
ORDER BY created_at DESC;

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

-- name: DeleteRolePermissions :exec
DELETE FROM role_permissions
WHERE role_id = $1;

-- name: AddRolePermission :exec
INSERT INTO role_permissions (role_id, permission_id)
VALUES ($1, $2)
ON CONFLICT (role_id, permission_id) DO NOTHING;
