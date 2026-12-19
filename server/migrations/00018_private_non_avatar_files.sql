-- +goose Up
UPDATE stored_files AS sf
SET visibility = 'private',
    updated_at = NOW()
WHERE sf.visibility = 'authenticated'
  AND (
    sf.category <> 'avatar'
    OR NOT EXISTS (
      SELECT 1
      FROM users AS u
      WHERE u.avatar_file_id = sf.id
    )
  );

-- +goose Down
-- Keep visibility private on rollback to avoid restoring access that may expose user files.
SELECT 1;
