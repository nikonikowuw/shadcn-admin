-- +goose Up
-- Make async_tasks.created_by nullable with ON DELETE SET NULL so deleting a user
-- who created historical tasks succeeds without a foreign key violation.
ALTER TABLE async_tasks
  ALTER COLUMN created_by DROP NOT NULL;

ALTER TABLE async_tasks
  DROP CONSTRAINT IF EXISTS async_tasks_created_by_fkey;

ALTER TABLE async_tasks
  ADD CONSTRAINT async_tasks_created_by_fkey
  FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE SET NULL;

-- Drop unused async_tasks.error_details column (never written by application code).
ALTER TABLE async_tasks
  DROP COLUMN IF EXISTS error_details;

-- Drop legacy users.role column; RBAC roles live exclusively in roles + user_roles.
ALTER TABLE users
  DROP COLUMN IF EXISTS role;

-- Database-level safety CHECK constraints using NOT VALID + VALIDATE to avoid blocking writes.
ALTER TABLE users
  ADD CONSTRAINT users_email_lower_chk
  CHECK (email = lower(email)) NOT VALID;
ALTER TABLE users
  VALIDATE CONSTRAINT users_email_lower_chk;

ALTER TABLE async_tasks
  ADD CONSTRAINT async_tasks_attempts_chk
  CHECK (max_attempts > 0 AND attempt >= 0) NOT VALID;
ALTER TABLE async_tasks
  VALIDATE CONSTRAINT async_tasks_attempts_chk;

ALTER TABLE api_keys
  ADD CONSTRAINT api_keys_expires_after_created_chk
  CHECK (expires_at IS NULL OR expires_at > created_at) NOT VALID;
ALTER TABLE api_keys
  VALIDATE CONSTRAINT api_keys_expires_after_created_chk;

-- +goose Down
ALTER TABLE api_keys
  DROP CONSTRAINT IF EXISTS api_keys_expires_after_created_chk;

ALTER TABLE async_tasks
  DROP CONSTRAINT IF EXISTS async_tasks_attempts_chk;

ALTER TABLE users
  DROP CONSTRAINT IF EXISTS users_email_lower_chk;

ALTER TABLE users
  ADD COLUMN IF NOT EXISTS role TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'admin'));

ALTER TABLE async_tasks
  ADD COLUMN IF NOT EXISTS error_details JSONB;

ALTER TABLE async_tasks
  DROP CONSTRAINT IF EXISTS async_tasks_created_by_fkey;

ALTER TABLE async_tasks
  ADD CONSTRAINT async_tasks_created_by_fkey
  FOREIGN KEY (created_by) REFERENCES users (id);
