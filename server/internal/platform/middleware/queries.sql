-- name: TakeRateLimitToken :one
INSERT INTO rate_limit_buckets AS buckets (bucket_key, tokens, updated_at)
VALUES (
    sqlc.arg(bucket_key)::text,
    sqlc.arg(burst)::double precision - 1,
    now()
)
ON CONFLICT (bucket_key) DO UPDATE
SET tokens = LEAST(
        sqlc.arg(burst)::double precision,
        buckets.tokens + EXTRACT(EPOCH FROM (now() - buckets.updated_at)) * sqlc.arg(rps)::double precision
    ) - 1,
    updated_at = now()
WHERE buckets.tokens + EXTRACT(EPOCH FROM (now() - buckets.updated_at)) * sqlc.arg(rps)::double precision >= 1
RETURNING tokens >= 0 AS allowed;

-- name: DeleteStaleRateLimitBuckets :execrows
DELETE FROM rate_limit_buckets
WHERE bucket_key IN (
    SELECT bucket_key
    FROM rate_limit_buckets
    WHERE updated_at < now() - interval '10 minutes'
    LIMIT sqlc.arg(batch_size)::int
);
