-- +goose Up
-- Shared per-client token bucket state so deployments running multiple API
-- replicas enforce one global rate limit. Single-node setups can keep the
-- in-memory backend via server.rate_limit_backend=memory.
CREATE TABLE rate_limit_buckets (
    bucket_key TEXT PRIMARY KEY,
    tokens DOUBLE PRECISION NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_rate_limit_buckets_updated_at ON rate_limit_buckets (updated_at);

-- +goose Down
DROP TABLE IF EXISTS rate_limit_buckets;
