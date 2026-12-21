//go:build integration

package role

import (
	"context"
	"os"
	"testing"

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

func TestRoleLifecycleCaseInsensitiveConflictAndPermissions(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	svc := NewService(NewRepo(pool))

	code := "int_role_" + uuid.NewString()[:8]
	created, err := svc.Create(ctx, CreateRequest{
		Code:        code,
		Name:        "Integration Role",
		Description: "For integration tests",
		Status:      StatusActive,
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM roles WHERE id = $1", created.ID)
	})

	// Case-insensitive duplicate code must map to ROLE_ALREADY_EXISTS.
	upperCode := string(rune(code[0]-32)) + code[1:]
	if _, dupErr := svc.Create(ctx, CreateRequest{
		Code: upperCode,
		Name: "Dup Role",
	}); !apperr.HasCode(dupErr, CodeAlreadyExists) {
		t.Fatalf("expected %s on case-insensitive duplicate code, got %v", CodeAlreadyExists, dupErr)
	}

	// Create two real permissions for SetPermissions batch test.
	perm1 := uuid.Must(uuid.NewV7())
	perm2 := uuid.Must(uuid.NewV7())
	_, err = pool.Exec(ctx, `
		INSERT INTO permissions (id, code, name, type, sort_order, status)
		VALUES ($1, $2, 'Test Perm 1', 'button', 1, 'active'),
		       ($3, $4, 'Test Perm 2', 'button', 2, 'active')
	`, perm1, "int:perm1:"+perm1.String()[:8], perm2, "int:perm2:"+perm2.String()[:8])
	if err != nil {
		t.Fatalf("insert test permissions: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM permissions WHERE id = ANY($1::uuid[])", []uuid.UUID{perm1, perm2})
	})

	// Invalid permission_id must map to ROLE_PERMISSION_NOT_FOUND without leaving partial state.
	missingPerm := uuid.Must(uuid.NewV7())
	if setErr := svc.SetPermissions(ctx, created.ID, []uuid.UUID{perm1, missingPerm}); !apperr.HasCode(setErr, CodePermissionNotFound) {
		t.Fatalf("expected %s for missing permission_id, got %v", CodePermissionNotFound, setErr)
	}

	// Assign with duplicate UUIDs succeeds atomically via unnest.
	if setErr := svc.SetPermissions(ctx, created.ID, []uuid.UUID{perm1, perm2, perm1}); setErr != nil {
		t.Fatalf("SetPermissions failed: %v", setErr)
	}
	gotIDs, err := svc.GetPermissions(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetPermissions failed: %v", err)
	}
	if len(gotIDs) != 2 {
		t.Fatalf("expected 2 deduplicated permission IDs, got %v", gotIDs)
	}

	// Clear permissions with empty slice.
	if clearErr := svc.SetPermissions(ctx, created.ID, []uuid.UUID{}); clearErr != nil {
		t.Fatalf("clear SetPermissions failed: %v", clearErr)
	}
	clearedIDs, err := svc.GetPermissions(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetPermissions after clear failed: %v", err)
	}
	if len(clearedIDs) != 0 {
		t.Fatalf("expected 0 permissions after clear, got %v", clearedIDs)
	}

	// SetPermissions on missing role returns ROLE_NOT_FOUND even with empty slice.
	if missErr := svc.SetPermissions(ctx, uuid.Must(uuid.NewV7()), []uuid.UUID{}); !apperr.HasCode(missErr, CodeNotFound) {
		t.Fatalf("expected %s on missing role SetPermissions, got %v", CodeNotFound, missErr)
	}

	// Update and Delete.
	updated, err := svc.Update(ctx, created.ID, UpdateRequest{
		Name:        "Updated Integration Role",
		Description: "Updated",
		Status:      StatusDisabled,
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updated.Name != "Updated Integration Role" || updated.Status != StatusDisabled {
		t.Fatalf("unexpected updated role: %+v", updated)
	}

	if err := svc.Delete(ctx, created.ID); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if err := svc.Delete(ctx, created.ID); !apperr.HasCode(err, CodeNotFound) {
		t.Fatalf("expected %s on missing role delete, got %v", CodeNotFound, err)
	}
}

func TestSystemRoleImmutability(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	svc := NewService(NewRepo(pool))

	sysID := uuid.Must(uuid.NewV7())
	_, err := pool.Exec(ctx, `
		INSERT INTO roles (id, code, name, description, is_system, status)
		VALUES ($1, $2, 'System Test', 'system', TRUE, 'active')
	`, sysID, "int_sys_"+sysID.String()[:8])
	if err != nil {
		t.Fatalf("insert system role: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM roles WHERE id = $1", sysID)
	})

	if _, err := svc.Update(ctx, sysID, UpdateRequest{Name: "System Test", Status: StatusDisabled}); !apperr.HasCode(err, CodeSystemImmutable) {
		t.Fatalf("expected %s on disable system role, got %v", CodeSystemImmutable, err)
	}
	if err := svc.Delete(ctx, sysID); !apperr.HasCode(err, CodeSystemImmutable) {
		t.Fatalf("expected %s on delete system role, got %v", CodeSystemImmutable, err)
	}
	if err := svc.SetPermissions(ctx, sysID, []uuid.UUID{}); !apperr.HasCode(err, CodeSystemImmutable) {
		t.Fatalf("expected %s on SetPermissions for system role, got %v", CodeSystemImmutable, err)
	}
}
