-- name: CreateStoredFile :one
INSERT INTO stored_files (
  id,
  storage_driver,
  storage_key,
  category,
  original_name,
  ext,
  mime_type,
  size_bytes,
  sha256,
  visibility,
  biz_type,
  biz_id,
  uploaded_by,
  expires_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING
  id,
  storage_driver,
  storage_key,
  category,
  original_name,
  ext,
  mime_type,
  size_bytes,
  sha256,
  visibility,
  biz_type,
  biz_id,
  uploaded_by,
  expires_at,
  deleted_at,
  created_at,
  updated_at;

-- name: GetStoredFileByID :one
SELECT
  id,
  storage_driver,
  storage_key,
  category,
  original_name,
  ext,
  mime_type,
  size_bytes,
  sha256,
  visibility,
  biz_type,
  biz_id,
  uploaded_by,
  expires_at,
  deleted_at,
  created_at,
  updated_at
FROM stored_files
WHERE id = $1
  AND deleted_at IS NULL;

-- name: SoftDeleteStoredFile :execrows
UPDATE stored_files
SET deleted_at = NOW(),
    updated_at = NOW()
WHERE id = $1
  AND deleted_at IS NULL;

-- name: BatchSoftDeleteStoredFiles :execrows
UPDATE stored_files
SET deleted_at = NOW(),
    updated_at = NOW()
WHERE id = ANY(sqlc.arg('ids')::uuid[])
  AND deleted_at IS NULL
  AND category NOT IN ('avatar', 'branding')
  AND (sqlc.arg('can_manage')::boolean OR uploaded_by = sqlc.arg('actor_id')::uuid);

-- name: ListStoredFilesForGC :many
SELECT
  id,
  storage_driver,
  storage_key
FROM stored_files
WHERE storage_driver = $3
  AND (
    (deleted_at IS NOT NULL AND deleted_at <= $1)
    OR (expires_at IS NOT NULL AND expires_at <= $2)
  )
ORDER BY COALESCE(deleted_at, expires_at) ASC
LIMIT $4;

-- name: HardDeleteStoredFile :execrows
DELETE FROM stored_files
WHERE id = $1;
