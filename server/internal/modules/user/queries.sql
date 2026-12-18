-- name: CreateUser :one
INSERT INTO users (id, email, password_hash, display_name, role, status)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, email, display_name, role, status, created_at, updated_at;

-- name: GetUserByID :one
SELECT id, email, display_name, role, status, created_at, updated_at
FROM users
WHERE id = $1;

-- name: UpdateUser :one
UPDATE users
SET display_name = $2,
    status = $3,
    updated_at = NOW()
WHERE id = $1
RETURNING id, email, display_name, role, status, created_at, updated_at;

-- name: UpdateUserPassword :execrows
UPDATE users
SET password_hash = $2,
    updated_at = NOW()
WHERE id = $1;

-- name: DeleteUser :execrows
DELETE FROM users
WHERE id = $1;

-- name: ListUserRoleIDs :many
SELECT role_id
FROM user_roles
WHERE user_id = $1;

-- name: DeleteUserRoles :exec
DELETE FROM user_roles
WHERE user_id = $1;

-- name: AddUserRoles :exec
INSERT INTO user_roles (user_id, role_id)
SELECT @user_id, unnest(@role_ids::uuid[])
ON CONFLICT (user_id, role_id) DO NOTHING;
