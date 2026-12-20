-- +goose Up
-- Shared per-client token bucket state so deployments running multiple API
-- replicas enforce one global rate limit. fillfactor = 70 leaves free space in
-- each page so per-request UPSERTs stay HOT (no index on updated_at).
CREATE TABLE rate_limit_buckets (
  bucket_key TEXT PRIMARY KEY,
  tokens DOUBLE PRECISION NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
) WITH (fillfactor = 70);

-- +goose Down
DROP TABLE IF EXISTS rate_limit_buckets;
