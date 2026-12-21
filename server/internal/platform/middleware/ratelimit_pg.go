package middleware

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/platform/database"
)

const (
	pgBucketCleanupInterval = 5 * time.Minute
	pgBucketCleanupTimeout  = 10 * time.Second

	deleteStaleRateLimitBucketsSQL = `
DELETE FROM rate_limit_buckets
WHERE bucket_key IN (
    SELECT bucket_key
    FROM rate_limit_buckets
    WHERE updated_at < now() - interval '10 minutes'
    LIMIT $1::int
)`

	//nolint:gosec // G101: SQL statement constant name contains "Token", not a credential.
	takeRateLimitTokenSQL = `
INSERT INTO rate_limit_buckets AS buckets (bucket_key, tokens, updated_at)
VALUES (
    $1::text,
    $2::double precision - 1,
    now()
)
ON CONFLICT (bucket_key) DO UPDATE
SET tokens = LEAST(
        $2::double precision,
        buckets.tokens + EXTRACT(EPOCH FROM (now() - buckets.updated_at)) * $3::double precision
    ) - 1,
    updated_at = now()
WHERE buckets.tokens + EXTRACT(EPOCH FROM (now() - buckets.updated_at)) * $3::double precision >= 1
RETURNING tokens >= 0 AS allowed`
)

// pgTokenBucketBackend implements a token bucket per key in PostgreSQL using one
// atomic INSERT ... ON CONFLICT statement, so concurrent replicas share state
// without issuing a read-modify-write round trip.
type pgTokenBucketBackend struct {
	pool  *pgxpool.Pool
	rps   float64
	burst int
	log   *slog.Logger
}

func newPGTokenBucketBackend(pool *pgxpool.Pool, rps float64, burst int, log *slog.Logger) *pgTokenBucketBackend {
	return &pgTokenBucketBackend{
		pool:  pool,
		rps:   rps,
		burst: burst,
		log:   log,
	}
}

// Allow consumes one token for key. A missing RETURNING row means the bucket
// had less than one token available, which the query expresses as pgx.ErrNoRows.
func (b *pgTokenBucketBackend) Allow(ctx context.Context, key string) (bool, error) {
	if key == "" {
		key = "unknown"
	}
	var allowed bool
	err := b.pool.QueryRow(ctx, takeRateLimitTokenSQL, key, float64(b.burst), b.rps).Scan(&allowed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return allowed, nil
}

func (b *pgTokenBucketBackend) deleteStaleBuckets(ctx context.Context, batchSize int32) (int64, error) {
	result, err := b.pool.Exec(ctx, deleteStaleRateLimitBucketsSQL, batchSize)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected(), nil
}

// cleanupLoop deletes buckets untouched for longer than the refill horizon so
// the shared table stays bounded by active client IPs.
func (b *pgTokenBucketBackend) cleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(pgBucketCleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cleanupCtx, cancel := context.WithTimeout(ctx, pgBucketCleanupTimeout)
			deleted, err := database.DeleteInBatches(cleanupCtx, database.DefaultDeleteBatchSize, b.deleteStaleBuckets)
			cancel()
			if err != nil {
				if ctx.Err() == nil {
					b.log.WarnContext(ctx, "prune stale rate limit buckets failed", slog.Any("error", err))
				}
				continue
			}
			if deleted > 0 {
				b.log.DebugContext(ctx, "pruned stale rate limit buckets", slog.Int64("count", deleted))
			}
		}
	}
}
