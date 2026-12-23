-- name: CreateUser :one
INSERT INTO users (id, email, password_hash, display_name, status)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, email, display_name, status, created_at, updated_at;

-- name: GetUserByID :one
SELECT
  u.id,
  u.email,
  u.display_name,
  COALESCE((
    SELECT r.code
    FROM user_roles ur
    INNER JOIN roles r ON r.id = ur.role_id
    WHERE ur.user_id = u.id
      AND r.status = 'active'
    ORDER BY CASE lower(r.code)
      WHEN 'super_admin' THEN 0
      WHEN 'admin' THEN 1
      ELSE 2
    END, r.code ASC
    LIMIT 1
  ), 'user')::text AS role,
  ARRAY(
    SELECT r.code
    FROM user_roles ur
    INNER JOIN roles r ON r.id = ur.role_id
    WHERE ur.user_id = u.id
      AND r.status = 'active'
    ORDER BY CASE lower(r.code)
      WHEN 'super_admin' THEN 0
      WHEN 'admin' THEN 1
      ELSE 2
    END, r.code ASC
  )::text[] AS role_codes,
  u.status,
  u.created_at,
  u.updated_at
FROM users u
WHERE u.id = $1;

-- name: UpdateUser :one
UPDATE users u
SET display_name = $2,
    status = $3,
    updated_at = NOW()
WHERE u.id = $1
RETURNING
  u.id,
  u.email,
  u.display_name,
  COALESCE((
    SELECT r.code
    FROM user_roles ur
    INNER JOIN roles r ON r.id = ur.role_id
    WHERE ur.user_id = u.id
      AND r.status = 'active'
    ORDER BY CASE lower(r.code)
      WHEN 'super_admin' THEN 0
      WHEN 'admin' THEN 1
      ELSE 2
    END, r.code ASC
    LIMIT 1
  ), 'user')::text AS role,
  ARRAY(
    SELECT r.code
    FROM user_roles ur
    INNER JOIN roles r ON r.id = ur.role_id
    WHERE ur.user_id = u.id
      AND r.status = 'active'
    ORDER BY CASE lower(r.code)
      WHEN 'super_admin' THEN 0
      WHEN 'admin' THEN 1
      ELSE 2
    END, r.code ASC
  )::text[] AS role_codes,
  u.status,
  u.created_at,
  u.updated_at;

-- name: UpdateUserPassword :execrows
UPDATE users
SET password_hash = $2,
    updated_at = NOW()
WHERE id = $1;

-- name: DeleteUserReturningAvatar :one
DELETE FROM users
WHERE id = $1
RETURNING avatar_file_id;

-- name: LockUser :one
SELECT id FROM users WHERE id = $1 FOR NO KEY UPDATE;

-- name: RevokeAccountCredentials :exec
SELECT revoke_account_credentials(sqlc.arg(user_id)::uuid, sqlc.arg(revoke_api_keys)::boolean);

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

-- name: HasSuperAdminRoleByIDs :one
SELECT EXISTS (
  SELECT 1
  FROM roles
  WHERE id = ANY(@role_ids::uuid[])
    AND lower(code) = 'super_admin'
) AS exists;
