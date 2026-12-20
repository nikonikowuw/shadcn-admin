-- +goose Up
-- Allow system-managed branding assets (such as dynamic site logos) in stored_files.
ALTER TABLE stored_files
  DROP CONSTRAINT IF EXISTS stored_files_category_check;

ALTER TABLE stored_files
  ADD CONSTRAINT stored_files_category_check
  CHECK (category IN ('avatar', 'branding', 'import', 'export', 'attachment'));

-- +goose Down
ALTER TABLE stored_files
  DROP CONSTRAINT IF EXISTS stored_files_category_check;

ALTER TABLE stored_files
  ADD CONSTRAINT stored_files_category_check
  CHECK (category IN ('avatar', 'import', 'export', 'attachment'));
