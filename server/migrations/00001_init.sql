-- +goose Up
-- Baseline migration placeholder ensuring migration table and extensions initialize cleanly.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- +goose Down
DROP EXTENSION IF EXISTS pg_trgm;
