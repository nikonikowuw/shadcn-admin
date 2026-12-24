//go:build integration

package user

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
		dsn = "postgres://postgres:postgres@localhost:5432/tianshu_test?sslmode=disable"
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := database.MigrateUp(context.Background(), pool, migrations.FS); err != nil {
		t.Fatalf("migrate test db: %v", err)
	}
	return pool
}

func TestUserLifecycleAndDuplicateEmail(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	svc := NewService(NewRepo(pool))

	email := "int-" + uuid.NewString() + "@example.com"
	created, err := svc.Create(ctx, CreateRequest{
		Email:       email,
		Password:    "StrongPass123!",
		DisplayName: "Integration User",
		Status:      StatusActive,
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	t.Cleanup(func() {
		_ = svc.Delete(context.Background(), uuid.New(), created.ID)
	})

	// Duplicate email must map to USER_ALREADY_EXISTS.
	if _, err := svc.Create(ctx, CreateRequest{
		Email:       email,
		Password:    "StrongPass123!",
		DisplayName: "Dup User",
	}); !apperr.HasCode(err, CodeAlreadyExists) {
		t.Fatalf("expected %s on duplicate email, got %v", CodeAlreadyExists, err)
	}

	// List with pagination metadata and verify LIKE wildcards are escaped literally.
	listResp, err := svc.List(ctx, ListQuery{Search: email, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if listResp.Pagination.Total != 1 || listResp.Pagination.Page != 1 || listResp.Pagination.PageSize != 10 {
		t.Fatalf("unexpected pagination: %+v", listResp.Pagination)
	}
	noneResp, err := svc.List(ctx, ListQuery{Search: "%", Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List wildcard search failed: %v", err)
	}
	if noneResp.Pagination.Total != 0 {
		t.Fatalf("expected literal %% search to match nothing, got %d", noneResp.Pagination.Total)
	}

	// 先制造密钥吊销失败，验证用户状态、刷新令牌和共享版本都回滚。
	tokenID := insertTestSession(t, pool, created.ID)
	keyID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO api_keys (id,user_id,name,key_prefix,key_hash) VALUES ($1,$2,'integration-revoke-failure','test',$3)`, keyID, created.ID, keyID.String()); err != nil {
		t.Fatalf("seed API key: %v", err)
	}
	const dropCheck = `ALTER TABLE api_keys DROP CONSTRAINT IF EXISTS integration_revoke_failure`
	t.Cleanup(func() { _, _ = pool.Exec(ctx, dropCheck) })
	const failRevoke = `ALTER TABLE api_keys ADD CONSTRAINT integration_revoke_failure CHECK (revoked_at IS NULL OR name <> 'integration-revoke-failure') NOT VALID`
	if _, err := pool.Exec(ctx, failRevoke); err != nil {
		t.Fatalf("install failure constraint: %v", err)
	}
	versionBefore := testAuthzVersion(t, pool)
	if _, err := svc.Update(ctx, uuid.New(), created.ID, UpdateRequest{Status: StatusDisabled}); err == nil {
		t.Fatal("disable must fail when key revocation fails")
	}
	if current, err := svc.repo.GetByID(ctx, created.ID); err != nil || current.Status != StatusActive {
		t.Fatalf("failed disable changed the account: status=%q err=%v", current.Status, err)
	}
	if sessionRevoked(t, pool, tokenID) || testAuthzVersion(t, pool) != versionBefore {
		t.Fatal("failed disable must not revoke the session or change the shared version")
	}
	if _, err := pool.Exec(ctx, dropCheck); err != nil {
		t.Fatalf("remove failure constraint: %v", err)
	}

	updatedName := "Updated User"
	updated, err := svc.Update(ctx, uuid.New(), created.ID, UpdateRequest{
		DisplayName: &updatedName,
		Status:      StatusDisabled,
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updated.DisplayName != "Updated User" || updated.Status != StatusDisabled {
		t.Fatalf("unexpected updated user: %+v", updated)
	}
	var keyRevoked bool
	if err := pool.QueryRow(ctx, `SELECT revoked_at IS NOT NULL FROM api_keys WHERE id=$1`, keyID).Scan(&keyRevoked); err != nil {
		t.Fatalf("read API key: %v", err)
	}
	if !keyRevoked || !sessionRevoked(t, pool, tokenID) || testAuthzVersion(t, pool) <= versionBefore {
		t.Fatal("disable must revoke both credentials and advance the shared version")
	}

	if _, err := svc.Update(ctx, uuid.New(), created.ID, UpdateRequest{Status: StatusActive}); err != nil {
		t.Fatalf("re-enable user before reset: %v", err)
	}
	resetTokenID := insertTestSession(t, pool, created.ID)
	if err := svc.ResetPassword(ctx, uuid.New(), created.ID, ResetPasswordRequest{NewPassword: "ResetPass123!"}); err != nil {
		t.Fatalf("ResetPassword failed: %v", err)
	}
	if !sessionRevoked(t, pool, resetTokenID) {
		t.Fatal("password reset must revoke the user's refresh session")
	}

	// Seed an async_tasks row and an avatar file so Delete verifies ON DELETE SET NULL
	// and avatar cleanup hook invocation in one pass.
	taskID := uuid.Must(uuid.NewV7())
	avatarFileID := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `
		INSERT INTO async_tasks (id, task_type, title, status, created_by)
		VALUES ($1, 'test.export', 'Delete User Test', 'succeeded', $2)
	`, taskID, created.ID); err != nil {
		t.Fatalf("seed async_tasks: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO stored_files (id, storage_driver, storage_key, category, original_name, mime_type, size_bytes, sha256, visibility, uploaded_by)
		VALUES ($1, 'local', $2, 'avatar', 'a.png', 'image/png', 4, 'deadbeef', 'authenticated', $3)
	`, avatarFileID, "avatars/"+avatarFileID.String()+".png", created.ID); err != nil {
		t.Fatalf("seed stored_files: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET avatar_file_id = $2 WHERE id = $1`, created.ID, avatarFileID); err != nil {
		t.Fatalf("set avatar_file_id: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM async_tasks WHERE id = $1`, taskID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM stored_files WHERE id = $1`, avatarFileID)
	})

	var cleanedAvatarID uuid.UUID
	svc.WithAvatarDeleteHook(func(_ context.Context, fileID uuid.UUID) {
		cleanedAvatarID = fileID
	})

	// Delete user and verify subsequent delete returns USER_NOT_FOUND.
	if err := svc.Delete(ctx, uuid.New(), created.ID); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if cleanedAvatarID != avatarFileID {
		t.Fatalf("expected avatar cleanup hook for %s, got %s", avatarFileID, cleanedAvatarID)
	}
	var taskOwner *uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT created_by FROM async_tasks WHERE id = $1`, taskID).Scan(&taskOwner); err != nil {
		t.Fatalf("query async_tasks after user delete: %v", err)
	}
	if taskOwner != nil {
		t.Fatalf("expected async_tasks.created_by to be NULL after user delete, got %s", *taskOwner)
	}
	if err := svc.Delete(ctx, uuid.New(), created.ID); !apperr.HasCode(err, CodeNotFound) {
		t.Fatalf("expected %s on missing user, got %v", CodeNotFound, err)
	}
	_ = apperr.CodeNotFound
}

func TestRoleReplacementLocksUserWithoutAssignments(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewRepo(pool)
	id := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id,email,display_name) VALUES ($1,$2,'Role lock')`, id, id.String()+"@example.com"); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, id) })

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := repo.queries.WithTx(tx).LockUser(ctx, id); err != nil {
		t.Fatalf("lock target: %v", err)
	}

	attempt, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if err := repo.SetRoles(attempt, id, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("replacement must wait for target user lock even when no assignments exist: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("release user lock: %v", err)
	}
	if err := repo.SetRoles(ctx, id, nil); err != nil {
		t.Fatalf("replacement failed after lock released: %v", err)
	}
}

func insertTestSession(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(), `INSERT INTO refresh_tokens (id,user_id,family_id,token_hash,expires_at) VALUES ($1,$2,$1,$3,now()+'1 hour'::interval)`, id, userID, id.String())
	if err != nil {
		t.Fatalf("seed refresh session: %v", err)
	}
	return id
}

func sessionRevoked(t *testing.T, pool *pgxpool.Pool, tokenID uuid.UUID) bool {
	t.Helper()
	var revoked bool
	if err := pool.QueryRow(context.Background(), `SELECT revoked_at IS NOT NULL FROM refresh_tokens WHERE id=$1`, tokenID).Scan(&revoked); err != nil {
		t.Fatalf("read refresh session: %v", err)
	}
	return revoked
}

func testAuthzVersion(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	var version int64
	if err := pool.QueryRow(context.Background(), `SELECT version FROM authz_cache_state WHERE singleton_id`).Scan(&version); err != nil {
		t.Fatalf("read shared permission version: %v", err)
	}
	return version
}
