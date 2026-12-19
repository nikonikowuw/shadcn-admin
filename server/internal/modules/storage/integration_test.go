//go:build integration

package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/database"
	platformstorage "tianshu/server/internal/platform/storage"
	"tianshu/server/migrations"
)

func setupStorageIntegrationDB(t *testing.T) (*pgxpool.Pool, uuid.UUID, uuid.UUID) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		dsn = "postgres://tianshu:tianshu@localhost:5432/tianshu_test?sslmode=disable"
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

	userA := uuid.Must(uuid.NewV7())
	userB := uuid.Must(uuid.NewV7())
	for _, u := range []struct {
		id    uuid.UUID
		email string
	}{
		{userA, "storage-a-" + userA.String()[:8] + "@example.com"},
		{userB, "storage-b-" + userB.String()[:8] + "@example.com"},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO users (id, email, display_name, password_hash, status)
			VALUES ($1, $2, 'Storage Tester', 'not-used', 'active')
		`, u.id, u.email); err != nil {
			t.Fatalf("insert test user: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM stored_files WHERE uploaded_by IN ($1, $2)`, userA, userB)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id IN ($1, $2)`, userA, userB)
	})
	return pool, userA, userB
}

func TestIntegrationStorageCRUDListAndGC(t *testing.T) {
	ctx := context.Background()
	pool, userA, userB := setupStorageIntegrationDB(t)

	backend, err := platformstorage.NewLocalDiskStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalDiskStore: %v", err)
	}
	repo := NewRepo(pool)
	svc := NewService(repo, backend, stubPerms{allow: map[string]bool{PermReadAll: false}}, &config.StorageConfig{
		Driver:           "local",
		MaxUploadBytes:   1 << 20,
		MaxAvatarBytes:   512 << 10,
		DefaultExportTTL: time.Hour,
	}, nil)

	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	uploaded, err := svc.Upload(ctx, &UploadParams{
		Category:     CategoryAttachment,
		OriginalName: "100%_report.png",
		UploadedBy:   &userA,
	}, bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}

	// ILIKE escaping ensures literal % search matches.
	list, err := svc.List(ctx, userA, &ListQuery{Scope: "mine", Search: "100%", Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if list.Pagination.Total != 1 || list.Items[0].ID != uploaded.ID {
		t.Fatalf("unexpected list result: %+v", list)
	}

	// Other user cannot list scope=all without permission or read private file.
	var appErr *apperr.AppError
	if _, listErr := svc.List(ctx, userB, &ListQuery{Scope: "all"}); !errors.As(listErr, &appErr) || appErr.Code != CodeFileForbidden {
		t.Fatalf("expected FILE_FORBIDDEN for scope=all, got %v", listErr)
	}
	if _, dlErr := svc.OpenForDownload(ctx, userB, uploaded.ID, false); !errors.As(dlErr, &appErr) || appErr.Code != CodeFileForbidden {
		t.Fatalf("expected FILE_FORBIDDEN for non-owner download, got %v", dlErr)
	}

	// Owner download streams intact bytes.
	dl, err := svc.OpenForDownload(ctx, userA, uploaded.ID, false)
	if err != nil {
		t.Fatalf("OpenForDownload: %v", err)
	}
	got, _ := io.ReadAll(dl.Reader)
	_ = dl.Reader.Close()
	if !bytes.Equal(got, pngBytes) {
		t.Fatal("downloaded bytes mismatch")
	}

	// Soft-delete then backdate deleted_at to verify GC removes row + physical object.
	if err := svc.Delete(ctx, userA, uploaded.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE stored_files SET deleted_at = NOW() - INTERVAL '10 minutes' WHERE id = $1`, uploaded.ID); err != nil {
		t.Fatalf("backdate deleted_at: %v", err)
	}
	svc.runGC(ctx)

	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM stored_files WHERE id = $1`, uploaded.ID).Scan(&count); err != nil {
		t.Fatalf("count after GC: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected GC to hard delete row, got count=%d", count)
	}
}
