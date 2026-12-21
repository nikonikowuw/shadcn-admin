//go:build integration

package middleware_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/database"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/middleware"
	"tianshu/server/migrations"
)

func setupRateLimitPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping real PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := database.NewPool(ctx, config.DatabaseConfig{
		DSN:             dsn,
		MaxConns:        4,
		MinConns:        0,
		MaxConnLifetime: time.Hour,
		MaxConnIdleTime: time.Minute,
	})
	if err != nil {
		t.Fatalf("database.NewPool failed: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := database.MigrateUp(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("database.MigrateUp failed: %v", err)
	}
	truncate := func() {
		if _, execErr := pool.Exec(context.Background(), "TRUNCATE TABLE rate_limit_buckets"); execErr != nil {
			t.Fatalf("truncate rate_limit_buckets failed: %v", execErr)
		}
	}
	truncate()
	t.Cleanup(truncate)
	return pool
}

func newRateLimitResponder(t *testing.T) *httpx.Responder {
	t.Helper()
	cat, err := i18n.NewDefaultCatalog()
	if err != nil {
		t.Fatalf("i18n.NewDefaultCatalog: %v", err)
	}
	return httpx.NewResponder(slog.New(slog.NewTextHandler(io.Discard, nil)), cat)
}

func TestPGSharedRateLimiterSharesBucketAcrossReplicas(t *testing.T) {
	pool := setupRateLimitPool(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	res := newRateLimitResponder(t)
	replicaA := middleware.NewPGSharedRateLimiter(ctx, pool, 0.001, 2, nil, nil)
	replicaB := middleware.NewPGSharedRateLimiter(ctx, pool, 0.001, 2, nil, nil)

	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handlerA := replicaA.Middleware(res)(ok)
	handlerB := replicaB.Middleware(res)(ok)

	call := func(h http.Handler, remoteAddr string) int {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
		req.RemoteAddr = remoteAddr
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	const clientIP = "198.51.100.7"
	if code := call(handlerA, clientIP+":1234"); code != http.StatusOK {
		t.Fatalf("expected first request allowed, got %d", code)
	}
	if code := call(handlerB, clientIP+":5678"); code != http.StatusOK {
		t.Fatalf("expected second request allowed on other replica, got %d", code)
	}
	// Burst=2 is a single global budget: the third request is rejected on either replica.
	if code := call(handlerA, clientIP+":9999"); code != http.StatusTooManyRequests {
		t.Fatalf("expected third request rejected on replica A, got %d", code)
	}
	if code := call(handlerB, clientIP+":9998"); code != http.StatusTooManyRequests {
		t.Fatalf("expected third request rejected on replica B, got %d", code)
	}

	var tokens float64
	if err := pool.QueryRow(ctx, "SELECT tokens FROM rate_limit_buckets WHERE bucket_key = $1", clientIP).Scan(&tokens); err != nil {
		t.Fatalf("read shared bucket row: %v", err)
	}
	if tokens >= 1 {
		t.Fatalf("expected shared bucket to be exhausted, tokens = %f", tokens)
	}

	// A different client keeps an independent bucket.
	if code := call(handlerA, "203.0.113.9:1111"); code != http.StatusOK {
		t.Fatalf("expected independent bucket allowed for other client, got %d", code)
	}

	// Stale buckets are pruned by the batched cleanup query.
	if _, err := pool.Exec(ctx, "UPDATE rate_limit_buckets SET updated_at = now() - interval '11 minutes' WHERE bucket_key = $1", clientIP); err != nil {
		t.Fatalf("age bucket row: %v", err)
	}
	tag, err := pool.Exec(ctx, `
		DELETE FROM rate_limit_buckets
		WHERE bucket_key IN (
			SELECT bucket_key
			FROM rate_limit_buckets
			WHERE updated_at < now() - interval '10 minutes'
			LIMIT $1::int
		)`, 100)
	if err != nil {
		t.Fatalf("delete stale rate limit buckets: %v", err)
	}
	if deleted := tag.RowsAffected(); deleted != 1 {
		t.Fatalf("expected 1 stale bucket pruned, got %d", deleted)
	}
}

func TestPGSharedRateLimiterFailsOpenWhenDatabaseUnavailable(t *testing.T) {
	pool := setupRateLimitPool(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	brokenPool, err := database.NewPool(ctx, config.DatabaseConfig{
		DSN:             os.Getenv("TEST_DATABASE_URL"),
		MaxConns:        1,
		MinConns:        0,
		MaxConnLifetime: time.Hour,
		MaxConnIdleTime: time.Minute,
	})
	if err != nil {
		t.Fatalf("database.NewPool: %v", err)
	}
	brokenPool.Close()

	res := newRateLimitResponder(t)
	limiter := middleware.NewPGSharedRateLimiter(ctx, brokenPool, 1, 1, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	handler := limiter.Middleware(res)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
	req.RemoteAddr = "198.51.100.8:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected fail-open 200 when limiter backend is unavailable, got %d: %s", rec.Code, rec.Body.String())
	}

	// Keep the valid pool referenced so cleanup order stays deterministic.
	_ = pool
}
