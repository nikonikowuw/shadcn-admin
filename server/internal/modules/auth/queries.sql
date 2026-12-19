-- name: CreateUser :one
INSERT INTO users (id, email, password_hash, display_name, role)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, email, password_hash, display_name, role, created_at, updated_at, status, avatar_file_id;

-- name: GetUserByID :one
SELECT id, email, password_hash, display_name, role, created_at, updated_at, status, avatar_file_id
FROM users
WHERE id = $1;

-- name: GetUserByEmailLower :one
SELECT id, email, password_hash, display_name, role, created_at, updated_at, status, avatar_file_id
FROM users
WHERE lower(email) = lower($1);

-- name: UpdateUserDisplayName :one
UPDATE users
SET display_name = $2,
    updated_at = NOW()
WHERE id = $1
RETURNING id, email, password_hash, display_name, role, created_at, updated_at, status, avatar_file_id;

-- name: GetUserAvatarForUpdate :one
SELECT avatar_file_id
FROM users
WHERE id = $1
FOR UPDATE;

-- name: UpdateUserAvatar :one
UPDATE users
SET avatar_file_id = $2,
    updated_at = NOW()
WHERE id = $1
RETURNING id, email, password_hash, display_name, role, created_at, updated_at, status, avatar_file_id;

-- name: UpdateUserPassword :exec
UPDATE users
SET password_hash = $2,
    updated_at = NOW()
WHERE id = $1;

-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (id, user_id, family_id, token_hash, expires_at, user_agent, ip_address)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, user_id, family_id, token_hash, expires_at, revoked_at, replaced_by, user_agent, ip_address, created_at;

-- name: GetRefreshTokenByHashForUpdate :one
SELECT id, user_id, family_id, token_hash, expires_at, revoked_at, replaced_by, user_agent, ip_address, created_at
FROM refresh_tokens
WHERE token_hash = $1
FOR UPDATE;

-- name: RevokeRefreshToken :exec
UPDATE refresh_tokens
SET revoked_at = NOW(),
    replaced_by = $2
WHERE id = $1
  AND revoked_at IS NULL;

-- name: RevokeRefreshTokenByHash :exec
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE token_hash = $1
  AND revoked_at IS NULL;

-- name: RevokeRefreshTokenFamily :exec
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE family_id = $1
  AND revoked_at IS NULL;

-- name: RevokeRefreshTokensByUser :exec
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE user_id = $1
  AND revoked_at IS NULL;

-- name: ListActiveRefreshTokensByUser :many
SELECT id, family_id, user_agent, ip_address, expires_at, created_at
FROM refresh_tokens
WHERE user_id = $1
  AND revoked_at IS NULL
  AND expires_at > NOW()
ORDER BY created_at DESC;

-- name: GetActiveRefreshTokenFamilyByHash :one
SELECT family_id
FROM refresh_tokens
WHERE user_id = $1
  AND token_hash = $2
  AND revoked_at IS NULL
  AND expires_at > NOW();

-- name: RevokeRefreshTokenFamilyByUser :execrows
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE family_id = $1
  AND user_id = $2
  AND revoked_at IS NULL;

-- name: RevokeOtherRefreshTokensByUser :exec
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE user_id = $1
  AND family_id <> $2
  AND revoked_at IS NULL;

-- name: DeleteExpiredRefreshTokens :execrows
DELETE FROM refresh_tokens
WHERE expires_at < NOW() - INTERVAL '7 days'
   OR (revoked_at IS NOT NULL AND revoked_at < NOW() - INTERVAL '7 days');

-- name: ListUserRoleCodes :many
SELECT r.code
FROM roles r
INNER JOIN user_roles ur ON ur.role_id = r.id
INNER JOIN users u ON u.id = ur.user_id
WHERE ur.user_id = $1
  AND u.status = 'active'
  AND r.status = 'active';

-- name: ListUserPermissions :many
SELECT DISTINCT p.id, p.parent_id, p.code, p.name, p.type, p.path, p.icon, p.sort_order
FROM permissions p
INNER JOIN role_permissions rp ON rp.permission_id = p.id
INNER JOIN user_roles ur ON ur.role_id = rp.role_id
INNER JOIN roles r ON r.id = ur.role_id
INNER JOIN users u ON u.id = ur.user_id
WHERE ur.user_id = $1
  AND u.status = 'active'
  AND r.status = 'active'
  AND p.status = 'active'
ORDER BY p.sort_order ASC;

-- name: ListAllActivePermissions :many
SELECT id, parent_id, code, name, type, path, icon, sort_order
FROM permissions
WHERE status = 'active'
ORDER BY sort_order ASC;

-- name: CountSuperAdminUsers :one
SELECT COUNT(*) AS count
FROM user_roles ur
INNER JOIN roles r ON r.id = ur.role_id
WHERE lower(r.code) = 'super_admin';

-- name: GetRoleIDByCode :one
SELECT id
FROM roles
WHERE lower(code) = lower($1);

-- name: GetRoleIDByCodeForUpdate :one
SELECT id
FROM roles
WHERE lower(code) = lower($1)
FOR UPDATE;

-- name: AssignUserRole :exec
INSERT INTO user_roles (user_id, role_id)
VALUES ($1, $2)
ON CONFLICT (user_id, role_id) DO NOTHING;
