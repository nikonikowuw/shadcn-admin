//go:build integration

package apikey

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/database"
	"tianshu/server/migrations"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping real PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := database.MigrateUp(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate test db: %v", err)
	}
	return pool
}

func TestIntegrationPerUserActiveKeyNameUniqueness(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	svc := NewService(NewRepository(pool))

	userA := uuid.Must(uuid.NewV7())
	userB := uuid.Must(uuid.NewV7())
	for _, u := range []struct {
		id    uuid.UUID
		email string
	}{
		{userA, "ak-a-" + userA.String()[:8] + "@example.com"},
		{userB, "ak-b-" + userB.String()[:8] + "@example.com"},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO users (id, email, password_hash, display_name, status)
			VALUES ($1, $2, 'hash', 'Test', 'active')
		`, u.id, u.email); err != nil {
			t.Fatalf("insert test user: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM users WHERE id = ANY($1::uuid[])", []uuid.UUID{userA, userB})
	})

	// User A creates "Cursor MCP".
	createdA, err := svc.Create(ctx, userA, []string{"item:read"}, CreateRequest{
		Name:   "Cursor MCP",
		Scopes: []string{"item:read"},
	})
	if err != nil {
		t.Fatalf("Create for userA: %v", err)
	}
	if len(createdA.KeyPrefix) == 0 || len(createdA.KeySuffix) != 4 {
		t.Fatalf("unexpected key prefix/suffix: %q / %q", createdA.KeyPrefix, createdA.KeySuffix)
	}

	// User A creating case-insensitive duplicate active key must fail with API_KEY_NAME_EXISTS.
	if _, err := svc.Create(ctx, userA, []string{"item:read"}, CreateRequest{
		Name:   "cursor mcp",
		Scopes: []string{"item:read"},
	}); !apperr.HasCode(err, CodeNameExists) {
		t.Fatalf("expected %s for duplicate active name, got %v", CodeNameExists, err)
	}

	// User B creating "Cursor MCP" is allowed (per-user isolation).
	if _, err := svc.Create(ctx, userB, []string{"item:read"}, CreateRequest{
		Name:   "Cursor MCP",
		Scopes: []string{"item:read"},
	}); err != nil {
		t.Fatalf("Create for userB with same name should succeed: %v", err)
	}

	// After User A revokes the key, the name can be reused.
	if err := svc.Revoke(ctx, createdA.ID, userA); err != nil {
		t.Fatalf("Revoke failed: %v", err)
	}
	if _, err := svc.Create(ctx, userA, []string{"item:read"}, CreateRequest{
		Name:   "Cursor MCP",
		Scopes: []string{"item:read"},
	}); err != nil {
		t.Fatalf("recreating revoked key name should succeed: %v", err)
	}
}

func TestIntegrationDisabledUserBlocksAndRevokesAPIKeys(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	svc := NewService(NewRepository(pool))

	userID := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, email, password_hash, display_name, status)
		VALUES ($1, $2, 'hash', 'Disable Test', 'active')
	`, userID, "ak-disable-"+userID.String()[:8]+"@example.com"); err != nil {
		t.Fatalf("insert test user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM users WHERE id = $1", userID)
	})

	created, err := svc.Create(ctx, userID, []string{"item:read"}, CreateRequest{
		Name:   "MCP Key",
		Scopes: []string{"item:read"},
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	if _, err := svc.ValidateRawKey(ctx, created.RawKey); err != nil {
		t.Fatalf("expected active user's key to validate, got %v", err)
	}

	// An issuance already in flight must wait for the same user row lock as disable.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin disable: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "UPDATE users SET status = 'disabled' WHERE id = $1", userID); err != nil {
		t.Fatalf("disable user: %v", err)
	}
	request := CreateRequest{Name: "Late MCP key", Scopes: []string{"item:read"}}
	issuance, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if _, err := svc.Create(issuance, userID, []string{"item:read"}, request); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("concurrent issuance did not wait for disable: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit disable: %v", err)
	}
	if _, err := svc.ValidateRawKey(ctx, created.RawKey); err == nil {
		t.Fatal("expected disabled user's key to fail validation")
	}
	if _, err := svc.Create(ctx, userID, []string{"item:read"}, request); !isAppErrCode(err, CodeUnauthorized) {
		t.Fatalf("key creation must reject a now-disabled owner: %v", err)
	}

	// Revoking keys on disable ensures key stays permanently revoked even if re-enabled.
	if err := svc.RevokeAllByUser(ctx, userID); err != nil {
		t.Fatalf("RevokeAllByUser failed: %v", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE users SET status = 'active' WHERE id = $1", userID); err != nil {
		t.Fatalf("re-enable user: %v", err)
	}
	if _, err := svc.ValidateRawKey(ctx, created.RawKey); err == nil {
		t.Fatal("expected revoked key to remain unusable after user re-enable")
	}
}
