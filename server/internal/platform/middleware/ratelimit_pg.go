package middleware

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/platform/database"
	"tianshu/server/internal/platform/middleware/internal/middlewaredb"
)

const (
	pgBucketCleanupInterval = 5 * time.Minute
	pgBucketCleanupTimeout  = 10 * time.Second
)

// pgTokenBucketBackend implements a token bucket per key in PostgreSQL using one
// atomic INSERT ... ON CONFLICT statement, so concurrent replicas share state
// without issuing a read-modify-write round trip.
type pgTokenBucketBackend struct {
	queries *middlewaredb.Queries
	rps     float64
	burst   int
	log     *slog.Logger
}

func newPGTokenBucketBackend(pool *pgxpool.Pool, rps float64, burst int, log *slog.Logger) *pgTokenBucketBackend {
	return &pgTokenBucketBackend{
		queries: middlewaredb.New(pool),
		rps:     rps,
		burst:   burst,
		log:     log,
	}
}

// Allow consumes one token for key. A missing RETURNING row means the bucket
// had less than one token available, which the query expresses as pgx.ErrNoRows.
func (b *pgTokenBucketBackend) Allow(ctx context.Context, key string) (bool, error) {
	if key == "" {
		key = "unknown"
	}
	allowed, err := b.queries.TakeRateLimitToken(ctx, middlewaredb.TakeRateLimitTokenParams{
		BucketKey: key,
		Burst:     float64(b.burst),
		Rps:       b.rps,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return allowed, nil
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
			deleted, err := database.DeleteInBatches(cleanupCtx, database.DefaultDeleteBatchSize, b.queries.DeleteStaleRateLimitBuckets)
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
