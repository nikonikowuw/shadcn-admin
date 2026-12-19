//go:build integration

package dashboard

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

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

func TestIntegrationDashboardAggregationQueries(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewRepo(pool)

	now := time.Now().UTC().Truncate(time.Second)
	marker := uuid.NewString()[:8]

	activeUserID := uuid.Must(uuid.NewV7())
	disabledUserID := uuid.Must(uuid.NewV7())
	activeKeyID := uuid.Must(uuid.NewV7())
	expiredKeyID := uuid.Must(uuid.NewV7())
	revokedKeyID := uuid.Must(uuid.NewV7())
	disabledOwnerKeyID := uuid.Must(uuid.NewV7())
	loginOKID := uuid.Must(uuid.NewV7())
	loginFailID := uuid.Must(uuid.NewV7())
	logoutID := uuid.Must(uuid.NewV7())
	opOKID := uuid.Must(uuid.NewV7())
	opFailID := uuid.Must(uuid.NewV7())

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM operation_logs WHERE id = ANY($1::uuid[])", []uuid.UUID{opOKID, opFailID})
		_, _ = pool.Exec(context.Background(), "DELETE FROM login_logs WHERE id = ANY($1::uuid[])", []uuid.UUID{loginOKID, loginFailID, logoutID})
		_, _ = pool.Exec(context.Background(), "DELETE FROM api_keys WHERE id = ANY($1::uuid[])", []uuid.UUID{activeKeyID, expiredKeyID, revokedKeyID, disabledOwnerKeyID})
		_, _ = pool.Exec(context.Background(), "DELETE FROM users WHERE id = ANY($1::uuid[])", []uuid.UUID{activeUserID, disabledUserID})
	})

	beforeUsers, err := repo.GetUserStats(ctx)
	if err != nil {
		t.Fatalf("GetUserStats before: %v", err)
	}
	beforeKeys, err := repo.CountActiveAPIKeys(ctx, now)
	if err != nil {
		t.Fatalf("CountActiveAPIKeys before: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO users (id, email, password_hash, display_name, status)
		VALUES
		  ($1, $3, 'hash', 'Active User', 'active'),
		  ($2, $4, 'hash', 'Disabled User', 'disabled')
	`, activeUserID, disabledUserID, "dash-active-"+marker+"@test.local", "dash-disabled-"+marker+"@test.local")
	if err != nil {
		t.Fatalf("insert users: %v", err)
	}

	createdPast := now.Add(-2 * time.Hour)
	past := now.Add(-1 * time.Hour)
	future := now.Add(24 * time.Hour)
	_, err = pool.Exec(ctx, `
		INSERT INTO api_keys (id, user_id, name, key_prefix, key_suffix, key_hash, scopes, expires_at, revoked_at, created_at)
		VALUES
		  ($1, $5, 'active', 'sk_a', '1111', $7, '{user:read}', $9, NULL, $13),
		  ($2, $5, 'expired', 'sk_b', '2222', $8, '{user:read}', $10, NULL, $13),
		  ($3, $5, 'revoked', 'sk_c', '3333', $11, '{user:read}', $9, $10, $13),
		  ($4, $6, 'disabled-owner', 'sk_d', '4444', $12, '{user:read}', $9, NULL, $13)
	`, activeKeyID, expiredKeyID, revokedKeyID, disabledOwnerKeyID, activeUserID, disabledUserID,
		"hash-a-"+marker, "hash-b-"+marker, future, past, "hash-c-"+marker, "hash-d-"+marker, createdPast)
	if err != nil {
		t.Fatalf("insert api_keys: %v", err)
	}

	// Place synthetic logs in a narrow historical window so shared DB state doesn't interfere.
	winStart := time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC)
	winEnd := winStart.Add(24 * time.Hour)
	_, err = pool.Exec(ctx, `
		INSERT INTO login_logs (id, request_id, user_id, email, event, status, client_ip, created_at)
		VALUES
		  ($1, $4, $5, 'a@test.local', 'login', 'success', '127.0.0.1', $6),
		  ($2, $4, NULL, 'b@test.local', 'login', 'failed', '127.0.0.1', $6),
		  ($3, $4, $5, 'a@test.local', 'logout', 'success', '127.0.0.1', $6)
	`, loginOKID, loginFailID, logoutID, "req-"+marker, activeUserID, winStart.Add(2*time.Hour))
	if err != nil {
		t.Fatalf("insert login_logs: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO operation_logs (id, request_id, user_id, action, method, path, status_code, latency_ms, client_ip, created_at)
		VALUES
		  ($1, $3, $4, 'create', 'POST', '/api/v1/users', 201, 5, '127.0.0.1', $5),
		  ($2, $3, $4, 'update', 'PATCH', '/api/v1/users/1', 400, 3, '127.0.0.1', $5)
	`, opOKID, opFailID, "req-"+marker, activeUserID, winStart.Add(3*time.Hour))
	if err != nil {
		t.Fatalf("insert operation_logs: %v", err)
	}

	afterUsers, err := repo.GetUserStats(ctx)
	if err != nil {
		t.Fatalf("GetUserStats after: %v", err)
	}
	if afterUsers.Total-beforeUsers.Total != 2 || afterUsers.Active-beforeUsers.Active != 1 || afterUsers.Disabled-beforeUsers.Disabled != 1 {
		t.Fatalf("unexpected user delta: before=%+v after=%+v", beforeUsers, afterUsers)
	}

	afterKeys, err := repo.CountActiveAPIKeys(ctx, now)
	if err != nil {
		t.Fatalf("CountActiveAPIKeys after: %v", err)
	}
	if afterKeys-beforeKeys != 1 {
		t.Fatalf("expected exactly 1 new active key, got before=%d after=%d", beforeKeys, afterKeys)
	}

	loginStats, err := repo.GetLoginStatsInRange(ctx, winStart, winEnd)
	if err != nil {
		t.Fatalf("GetLoginStatsInRange: %v", err)
	}
	if loginStats.Total != 2 || loginStats.Success != 1 || loginStats.Failed != 1 {
		t.Fatalf("expected login stats {2 1 1} (excluding logout), got %+v", loginStats)
	}

	trend, err := repo.GetOperationTrend(ctx, "UTC", winStart, winEnd)
	if err != nil {
		t.Fatalf("GetOperationTrend: %v", err)
	}
	if len(trend) != 1 || trend[0].Date != "2020-01-02" || trend[0].Total != 2 || trend[0].Success != 1 || trend[0].Failed != 1 {
		t.Fatalf("unexpected operation trend: %+v", trend)
	}
}
