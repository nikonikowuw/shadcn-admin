-- name: CreateAPIKey :one
INSERT INTO api_keys (
    id,
    user_id,
    name,
    key_prefix,
    key_suffix,
    key_hash,
    scopes,
    expires_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING id, user_id, name, key_prefix, key_suffix, scopes, expires_at, last_used_at, revoked_at, created_at, updated_at;

-- name: ListAPIKeysByUser :many
SELECT
    id,
    user_id,
    name,
    key_prefix,
    key_suffix,
    scopes,
    expires_at,
    last_used_at,
    revoked_at,
    created_at,
    updated_at
FROM api_keys
WHERE user_id = $1
  AND revoked_at IS NULL
ORDER BY created_at DESC;

-- name: GetAPIKeyByHash :one
SELECT
    k.id,
    k.user_id,
    k.name,
    k.key_prefix,
    k.key_suffix,
    k.scopes,
    k.expires_at,
    k.last_used_at,
    k.revoked_at,
    k.created_at,
    k.updated_at,
    u.status AS user_status
FROM api_keys k
INNER JOIN users u ON u.id = k.user_id
WHERE k.key_hash = $1
  AND k.revoked_at IS NULL
LIMIT 1;

-- name: RevokeAPIKey :execrows
UPDATE api_keys
SET revoked_at = NOW(),
    updated_at = NOW()
WHERE id = $1
  AND user_id = $2
  AND revoked_at IS NULL;

-- name: RevokeAPIKeysByUser :exec
UPDATE api_keys
SET revoked_at = NOW(),
    updated_at = NOW()
WHERE user_id = $1
  AND revoked_at IS NULL;

-- name: TouchAPIKeyLastUsed :exec
UPDATE api_keys
SET last_used_at = NOW()
WHERE id = $1
  AND (last_used_at IS NULL OR last_used_at < NOW() - INTERVAL '1 minute');
