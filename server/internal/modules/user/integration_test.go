//go:build integration

package user

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/platform/apperr"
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

	// Update user to disabled must trigger registered disable hooks.
	var disabledHookCalledWith uuid.UUID
	svc.WithDisableHooks(func(_ context.Context, userID uuid.UUID) error {
		disabledHookCalledWith = userID
		return nil
	})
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
	if disabledHookCalledWith != created.ID {
		t.Fatalf("expected disable hook called with %s, got %s", created.ID, disabledHookCalledWith)
	}

	// ResetPassword updates password_hash and triggers registered passwordResetHooks.
	var resetHookCalledWith uuid.UUID
	svc.WithPasswordResetHooks(func(_ context.Context, userID uuid.UUID) error {
		resetHookCalledWith = userID
		return nil
	})
	if err := svc.ResetPassword(ctx, uuid.New(), created.ID, ResetPasswordRequest{NewPassword: "ResetPass123!"}); err != nil {
		t.Fatalf("ResetPassword failed: %v", err)
	}
	if resetHookCalledWith != created.ID {
		t.Fatalf("expected password reset hook called with %s, got %s", created.ID, resetHookCalledWith)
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
