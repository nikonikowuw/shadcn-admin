//go:build integration

package app

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/platform/database"
	"tianshu/server/migrations"
)

func TestSeedDoesNotInvalidateUnchangedPermissions(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := database.MigrateUp(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	readVersion := func() int64 {
		t.Helper()
		var version int64
		if err := pool.QueryRow(ctx, `SELECT version FROM authz_cache_state WHERE singleton_id`).Scan(&version); err != nil {
			t.Fatal(err)
		}
		return version
	}
	if err := seedRBAC(ctx, pool, slog.Default(), seedDefaults{}); err != nil {
		t.Fatal(err)
	}
	before := readVersion()
	if err := seedRBAC(ctx, pool, slog.Default(), seedDefaults{}); err != nil {
		t.Fatal(err)
	}
	if after := readVersion(); after != before {
		t.Fatalf("idempotent seed advanced the authorization version from %d to %d", before, after)
	}
}
