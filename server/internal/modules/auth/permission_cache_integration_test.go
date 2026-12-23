//go:build integration

package auth

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/database"
	"tianshu/server/migrations"
)

func TestPermissionCacheSeesCommittedAuthorizationChange(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	writer, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	if err := database.MigrateUp(ctx, writer, migrations.FS); err != nil {
		t.Fatal(err)
	}
	reader, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	userID, roleID, permID := uuid.New(), uuid.New(), uuid.New()
	code := "test:" + permID.String()
	mustExec := func(query string, args ...any) {
		t.Helper()
		if _, err := writer.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(`INSERT INTO users (id,email,display_name) VALUES ($1,$2,'Cache test')`, userID, userID.String()+"@example.com")
	defer mustExec(`DELETE FROM users WHERE id=$1`, userID)
	mustExec(`INSERT INTO roles (id,code,name) VALUES ($1,$2,'Cache test')`, roleID, roleID.String())
	defer mustExec(`DELETE FROM roles WHERE id=$1`, roleID)
	mustExec(`INSERT INTO permissions (id,code,name,type) VALUES ($1,$2,'Cache test','api')`, permID, code)
	defer mustExec(`DELETE FROM permissions WHERE id=$1`, permID)
	mustExec(`INSERT INTO user_roles (user_id,role_id) VALUES ($1,$2)`, userID, roleID)
	mustExec(`INSERT INTO role_permissions (role_id,permission_id) VALUES ($1,$2)`, roleID, permID)

	repo := NewRepo(reader)
	svc := NewService(repo, nil, config.AuthConfig{}, nil)
	check := func(want bool) {
		t.Helper()
		got, err := svc.HasPermission(ctx, userID, code)
		if err != nil || got != want {
			t.Fatalf("authorization got %v, want %v; err=%v", got, want, err)
		}
	}
	check(true)

	change := func(commit bool) {
		t.Helper()
		tx, err := writer.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `DELETE FROM role_permissions WHERE role_id=$1 AND permission_id=$2`, roleID, permID); err != nil {
			t.Fatal(err)
		}
		check(true)
		if commit {
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}
	change(false)
	check(true)

	version, err := repo.GetAuthzCacheVersion(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := writer.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `TRUNCATE role_permissions`); err != nil {
		t.Fatal(err)
	}
	var truncatedVersion int64
	if err := tx.QueryRow(ctx, `SELECT version FROM authz_cache_state WHERE singleton_id`).Scan(&truncatedVersion); err != nil {
		t.Fatal(err)
	}
	if truncatedVersion <= version {
		t.Fatal("truncate did not advance the shared permission version in its transaction")
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.GetAuthzCacheVersion(ctx); err != nil || got != version {
		t.Fatalf("rollback changed shared version: got %d, want %d; err=%v", got, version, err)
	}
	check(true)

	change(true)
	check(false)
}
