//go:build integration

package auditlog

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/modules/auditlog/internal/auditlogdb"
	"tianshu/server/internal/platform/database"
	"tianshu/server/internal/platform/httpx"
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

func TestIntegrationRepoSearchEscapeUTF8AndPurge(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewRepo(pool)

	now := time.Now().UTC()
	oldTime := now.Add(-100 * 24 * time.Hour)

	percentOpID := uuid.Must(uuid.NewV7())
	plainOpID := uuid.Must(uuid.NewV7())
	oldOpID := uuid.Must(uuid.NewV7())
	loginID := uuid.Must(uuid.NewV7())
	oldLoginID := uuid.Must(uuid.NewV7())

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM operation_logs WHERE id = ANY($1::uuid[])", []uuid.UUID{percentOpID, plainOpID, oldOpID})
		_, _ = pool.Exec(context.Background(), "DELETE FROM login_logs WHERE id = ANY($1::uuid[])", []uuid.UUID{loginID, oldLoginID})
	})

	marker := "int-" + uuid.NewString()[:8]
	utf8Msg := httpx.TruncateUTF8(strings.Repeat("错", 300), 512)

	if err := repo.InsertOperationLog(ctx, &auditlogdb.InsertOperationLogParams{
		ID:           percentOpID,
		RequestID:    marker + "-1",
		Module:       "items",
		Action:       "create",
		Method:       "POST",
		Path:         "/api/v1/items/100%real_" + marker,
		StatusCode:   400,
		LatencyMs:    12,
		ClientIp:     "127.0.0.1",
		ErrorMessage: utf8Msg,
		CreatedAt:    now,
	}); err != nil {
		t.Fatalf("InsertOperationLog percentOp: %v", err)
	}

	if err := repo.InsertOperationLog(ctx, &auditlogdb.InsertOperationLogParams{
		ID:         plainOpID,
		RequestID:  marker + "-2",
		Module:     "items",
		Action:     "create",
		Method:     "POST",
		Path:       "/api/v1/items/1000realx" + marker,
		StatusCode: 201,
		LatencyMs:  5,
		ClientIp:   "127.0.0.1",
		CreatedAt:  now,
	}); err != nil {
		t.Fatalf("InsertOperationLog plainOp: %v", err)
	}

	if err := repo.InsertOperationLog(ctx, &auditlogdb.InsertOperationLogParams{
		ID:         oldOpID,
		RequestID:  marker + "-old",
		Module:     "items",
		Action:     "delete",
		Method:     "DELETE",
		Path:       "/api/v1/items/old",
		StatusCode: 204,
		LatencyMs:  3,
		ClientIp:   "127.0.0.1",
		CreatedAt:  oldTime,
	}); err != nil {
		t.Fatalf("InsertOperationLog oldOp: %v", err)
	}

	// Literal % in search must match only 100%real, not 1000realx.
	items, total, err := repo.ListOperationLogs(ctx, &OperationLogFilter{
		Search: "100%real_" + marker,
		Page:   1,
		Limit:  20,
	})
	if err != nil {
		t.Fatalf("ListOperationLogs: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].ID != percentOpID {
		t.Fatalf("expected literal LIKE match on percentOpID, got total=%d items=%+v", total, items)
	}

	gotOp, err := repo.GetOperationLogByID(ctx, percentOpID)
	if err != nil || gotOp.ErrorMessage != utf8Msg {
		t.Fatalf("GetOperationLogByID failed: err=%v got=%+v", err, gotOp)
	}

	if err := repo.InsertLoginLog(ctx, &auditlogdb.InsertLoginLogParams{
		ID:        loginID,
		RequestID: marker + "-l1",
		Email:     marker + "_a@example.com",
		Event:     "login",
		Status:    "success",
		ClientIp:  "127.0.0.1",
		CreatedAt: now,
	}); err != nil {
		t.Fatalf("InsertLoginLog: %v", err)
	}
	if err := repo.InsertLoginLog(ctx, &auditlogdb.InsertLoginLogParams{
		ID:        oldLoginID,
		RequestID: marker + "-lold",
		Email:     marker + "-old@example.com",
		Event:     "login",
		Status:    "failed",
		ClientIp:  "127.0.0.1",
		CreatedAt: oldTime,
	}); err != nil {
		t.Fatalf("InsertLoginLog old: %v", err)
	}

	loginItems, loginTotal, err := repo.ListLoginLogs(ctx, &LoginLogFilter{
		Search: marker + "_a",
		Page:   1,
		Limit:  20,
	})
	if err != nil {
		t.Fatalf("ListLoginLogs: %v", err)
	}
	if loginTotal != 1 || len(loginItems) != 1 || loginItems[0].ID != loginID {
		t.Fatalf("expected literal LIKE match on loginID, got total=%d items=%+v", loginTotal, loginItems)
	}

	// Purge older than 90 days must delete oldOpID and oldLoginID, preserving current rows.
	purged, err := repo.PurgeBefore(ctx, now.Add(-90*24*time.Hour))
	if err != nil {
		t.Fatalf("PurgeBefore: %v", err)
	}
	if purged < 2 {
		t.Fatalf("expected at least 2 purged rows, got %d", purged)
	}
	if _, err := repo.GetOperationLogByID(ctx, percentOpID); err != nil {
		t.Fatalf("recent operation log should still exist: %v", err)
	}
	if _, err := repo.GetLoginLogByID(ctx, loginID); err != nil {
		t.Fatalf("recent login log should still exist: %v", err)
	}
}

func TestIntegrationOperationLogActorEmailSurvivesUserDeletion(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewRepo(pool)

	userID := uuid.Must(uuid.NewV7())
	opID := uuid.Must(uuid.NewV7())
	email := "actor-" + uuid.NewString()[:8] + "@example.com"

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM operation_logs WHERE id = $1", opID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM users WHERE id = $1", userID)
	})

	if _, err := pool.Exec(ctx,
		"INSERT INTO users (id, email, password_hash, display_name) VALUES ($1, $2, 'x', 'Actor')",
		userID, email,
	); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	if err := repo.InsertOperationLog(ctx, &auditlogdb.InsertOperationLogParams{
		ID:         opID,
		UserID:     &userID,
		Module:     "users",
		Action:     "update",
		Method:     "PATCH",
		Path:       "/api/v1/users/" + userID.String(),
		StatusCode: 200,
		CreatedAt:  time.Now().UTC(),
	}); err != nil {
		t.Fatalf("InsertOperationLog: %v", err)
	}

	if _, err := pool.Exec(ctx, "DELETE FROM users WHERE id = $1", userID); err != nil {
		t.Fatalf("delete user: %v", err)
	}

	got, err := repo.GetOperationLogByID(ctx, opID)
	if err != nil {
		t.Fatalf("GetOperationLogByID: %v", err)
	}
	if got.UserID != nil || got.ActorEmail != email {
		t.Fatalf("expected user_id=nil actor_email=%q, got user_id=%v actor_email=%q", email, got.UserID, got.ActorEmail)
	}
}

func TestIntegrationRepoTimeRangeHalfOpenBoundary(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewRepo(pool)

	base := time.Date(2026, 2, 10, 0, 0, 0, 0, time.UTC)
	end := base.Add(24 * time.Hour)
	mod := "tr-" + uuid.NewString()[:8]

	beforeOpID := uuid.Must(uuid.NewV7())
	startOpID := uuid.Must(uuid.NewV7())
	endOpID := uuid.Must(uuid.NewV7())
	startLoginID := uuid.Must(uuid.NewV7())
	endLoginID := uuid.Must(uuid.NewV7())

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM operation_logs WHERE id = ANY($1::uuid[])", []uuid.UUID{beforeOpID, startOpID, endOpID})
		_, _ = pool.Exec(context.Background(), "DELETE FROM login_logs WHERE id = ANY($1::uuid[])", []uuid.UUID{startLoginID, endLoginID})
	})

	for _, tc := range []struct {
		id uuid.UUID
		at time.Time
	}{
		{beforeOpID, base.Add(-time.Microsecond)},
		{startOpID, base},
		{endOpID, end},
	} {
		if err := repo.InsertOperationLog(ctx, &auditlogdb.InsertOperationLogParams{
			ID:         tc.id,
			RequestID:  mod,
			Module:     mod,
			Action:     "create",
			Method:     "POST",
			Path:       "/api/v1/items",
			StatusCode: 201,
			CreatedAt:  tc.at,
		}); err != nil {
			t.Fatalf("InsertOperationLog %v: %v", tc.at, err)
		}
	}

	opFilter := &OperationLogFilter{Module: mod, StartAt: &base, EndAt: &end, Page: 1, Limit: 20}
	opItems, opTotal, err := repo.ListOperationLogs(ctx, opFilter)
	if err != nil {
		t.Fatalf("ListOperationLogs: %v", err)
	}
	if opTotal != 1 || len(opItems) != 1 || opItems[0].ID != startOpID {
		t.Fatalf("expected only startOpID in [%v, %v), got total=%d items=%+v", base, end, opTotal, opItems)
	}
	opCount, err := repo.CountOperationLogs(ctx, opFilter)
	if err != nil || opCount != 1 {
		t.Fatalf("CountOperationLogs expected 1, got count=%d err=%v", opCount, err)
	}
	batch, err := repo.ListOperationLogsBatch(ctx, opFilter, nil, nil, 10)
	if err != nil || len(batch) != 1 || batch[0].ID != startOpID {
		t.Fatalf("ListOperationLogsBatch expected [startOpID], got %+v err=%v", batch, err)
	}

	for _, tc := range []struct {
		id uuid.UUID
		at time.Time
	}{
		{startLoginID, base},
		{endLoginID, end},
	} {
		if err := repo.InsertLoginLog(ctx, &auditlogdb.InsertLoginLogParams{
			ID:        tc.id,
			RequestID: mod,
			Email:     mod + "@example.com",
			Event:     "login",
			Status:    "success",
			CreatedAt: tc.at,
		}); err != nil {
			t.Fatalf("InsertLoginLog %v: %v", tc.at, err)
		}
	}

	loginItems, loginTotal, err := repo.ListLoginLogs(ctx, &LoginLogFilter{
		Search:  mod,
		StartAt: &base,
		EndAt:   &end,
		Page:    1,
		Limit:   20,
	})
	if err != nil {
		t.Fatalf("ListLoginLogs: %v", err)
	}
	if loginTotal != 1 || len(loginItems) != 1 || loginItems[0].ID != startLoginID {
		t.Fatalf("expected only startLoginID in [%v, %v), got total=%d items=%+v", base, end, loginTotal, loginItems)
	}
}
