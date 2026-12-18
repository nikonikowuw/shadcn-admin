-- +goose Up
WITH ranked AS (
  SELECT
    id,
    ROW_NUMBER() OVER (
      PARTITION BY user_id, lower(name)
      ORDER BY created_at DESC, id DESC
    ) AS rn
  FROM api_keys
  WHERE revoked_at IS NULL
)
UPDATE api_keys AS k
SET name = left(k.name, 88) || ' (' || left(k.id::text, 8) || ')',
    updated_at = NOW()
FROM ranked AS r
WHERE k.id = r.id
  AND r.rn > 1;

CREATE UNIQUE INDEX IF NOT EXISTS uk_api_keys_user_active_name
  ON api_keys (user_id, lower(name))
  WHERE revoked_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS uk_api_keys_user_active_name;
