//go:build integration

package database_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/database"
)

func setupIntegrationPool(t *testing.T) *pgxpool.Pool {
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
	return pool
}

func TestWithTxRollsBackOnPanic(t *testing.T) {
	pool := setupIntegrationPool(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx, "DROP TABLE IF EXISTS withtx_panic_test"); err != nil {
		t.Fatalf("drop test table: %v", err)
	}
	if _, err := pool.Exec(ctx, "CREATE TABLE withtx_panic_test (id UUID PRIMARY KEY)"); err != nil {
		t.Fatalf("create test table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DROP TABLE IF EXISTS withtx_panic_test")
	})

	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("generate id: %v", err)
	}
	const panicSentinel = "withtx panic sentinel"

	func() {
		defer func() {
			recovered := recover()
			if recovered != panicSentinel {
				t.Fatalf("expected original panic %q to propagate, got %v", panicSentinel, recovered)
			}
		}()
		_ = database.WithTx(ctx, pool, func(tx pgx.Tx) error {
			if _, execErr := tx.Exec(ctx, "INSERT INTO withtx_panic_test (id) VALUES ($1)", id); execErr != nil {
				t.Fatalf("insert inside tx: %v", execErr)
			}
			panic(panicSentinel)
		})
		t.Fatal("expected WithTx to panic")
	}()

	var count int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM withtx_panic_test").Scan(&count); err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected panic to roll back insert, found %d rows", count)
	}
	if leaked := pool.Stat().AcquiredConns(); leaked != 0 {
		t.Fatalf("expected no acquired connections after panic rollback, got %d", leaked)
	}

	// Error path still rolls back and combines rollback failures without losing the original error.
	abortErr := errors.New("abort transaction")
	id2, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("generate id: %v", err)
	}
	err = database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		if _, execErr := tx.Exec(ctx, "INSERT INTO withtx_panic_test (id) VALUES ($1)", id2); execErr != nil {
			return execErr
		}
		return abortErr
	})
	if !errors.Is(err, abortErr) {
		t.Fatalf("expected abort error to be preserved, got %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM withtx_panic_test").Scan(&count); err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected returned error to roll back insert, found %d rows", count)
	}

	// Successful path commits and releases the connection.
	id3, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("generate id: %v", err)
	}
	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, "INSERT INTO withtx_panic_test (id) VALUES ($1)", id3)
		return execErr
	}); err != nil {
		t.Fatalf("commit transaction: %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM withtx_panic_test").Scan(&count); err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected committed row, found %d rows", count)
	}
	if leaked := pool.Stat().AcquiredConns(); leaked != 0 {
		t.Fatalf("expected no acquired connections after commit, got %d", leaked)
	}

	// Cancelled caller context still rolls back cleanly without appending a rollback error.
	cancelCtx, cancel := context.WithCancel(ctx)
	id4, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("generate id: %v", err)
	}
	err = database.WithTx(cancelCtx, pool, func(tx pgx.Tx) error {
		if _, execErr := tx.Exec(cancelCtx, "INSERT INTO withtx_panic_test (id) VALUES ($1)", id4); execErr != nil {
			return execErr
		}
		cancel()
		return context.Canceled
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if err.Error() != context.Canceled.Error() {
		t.Fatalf("expected clean rollback without joined rollback error, got %q", err.Error())
	}
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM withtx_panic_test").Scan(&count); err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected cancelled transaction rolled back, found %d rows", count)
	}
	if leaked := pool.Stat().AcquiredConns(); leaked != 0 {
		t.Fatalf("expected no acquired connections after cancelled rollback, got %d", leaked)
	}
}
