//go:build integration

package permission

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/database"
	"tianshu/server/migrations"
)

func int32Ptr(v int32) *int32 { return &v }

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

// cleanupPermissions breaks the self-referencing FK before deleting test rows and escapes LIKE wildcards.
func cleanupPermissions(t *testing.T, pool *pgxpool.Pool, prefix string) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		pattern := database.EscapeLikePattern(prefix) + "%"
		_, _ = pool.Exec(ctx, `UPDATE permissions SET parent_id = NULL WHERE code LIKE $1 ESCAPE '\'`, pattern)
		_, _ = pool.Exec(ctx, `DELETE FROM permissions WHERE code LIKE $1 ESCAPE '\'`, pattern)
	})
}

func TestPermissionLifecycleConstraintsAndHierarchy(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	svc := NewService(NewRepo(pool))

	prefix := "int_perm_" + uuid.NewString()[:8]
	root, err := svc.Create(ctx, &CreateRequest{
		Code:      prefix + ":root",
		Name:      "Integration Root",
		Type:      TypeMenu,
		SortOrder: 1,
		Status:    StatusActive,
	})
	if err != nil {
		t.Fatalf("create root: %v", err)
	}
	cleanupPermissions(t, pool, prefix)

	// Case-insensitive duplicate code must map to PERMISSION_ALREADY_EXISTS.
	if _, dupErr := svc.Create(ctx, &CreateRequest{
		Code: strings.ToUpper(root.Code),
		Name: "Dup",
		Type: TypeMenu,
	}); !apperr.HasCode(dupErr, CodeAlreadyExists) {
		t.Fatalf("expected %s on case-insensitive duplicate code, got %v", CodeAlreadyExists, dupErr)
	}

	// Non-existent parent_id must map FK violation to PERMISSION_PARENT_NOT_FOUND.
	missingParent := uuid.Must(uuid.NewV7())
	if _, pErr := svc.Create(ctx, &CreateRequest{
		ParentID: &missingParent,
		Code:     prefix + ":orphan",
		Name:     "Orphan",
		Type:     TypeButton,
	}); !apperr.HasCode(pErr, CodeParentNotFound) {
		t.Fatalf("expected %s on missing parent_id, got %v", CodeParentNotFound, pErr)
	}

	child, err := svc.Create(ctx, &CreateRequest{
		ParentID:  &root.ID,
		Code:      prefix + ":child",
		Name:      "Integration Child",
		Type:      TypeButton,
		SortOrder: 2,
	})
	if err != nil {
		t.Fatalf("create child: %v", err)
	}

	// Deleting parent with child must map ON DELETE RESTRICT (23001) to PERMISSION_HAS_CHILDREN.
	if delErr := svc.Delete(ctx, root.ID); !apperr.HasCode(delErr, CodeHasChildren) {
		t.Fatalf("expected %s on deleting parent with child, got %v", CodeHasChildren, delErr)
	}

	// Setting parent to descendant must map to PERMISSION_CYCLIC_HIERARCHY.
	if _, cycErr := svc.Update(ctx, root.ID, &UpdateRequest{
		ParentID:  optUUID(&child.ID),
		Name:      strPtr("Integration Root"),
		Type:      strPtr(TypeMenu),
		SortOrder: int32Ptr(1),
		Status:    strPtr(StatusActive),
	}); !apperr.HasCode(cycErr, CodeCyclicHierarchy) {
		t.Fatalf("expected %s on cycle update, got %v", CodeCyclicHierarchy, cycErr)
	}

	// Updating missing ID -> PERMISSION_NOT_FOUND; updating to missing parent -> PERMISSION_PARENT_NOT_FOUND.
	if _, missErr := svc.Update(ctx, uuid.Must(uuid.NewV7()), &UpdateRequest{
		Name:   strPtr("Missing"),
		Type:   strPtr(TypeMenu),
		Status: strPtr(StatusActive),
	}); !apperr.HasCode(missErr, CodeNotFound) {
		t.Fatalf("expected %s on missing update target, got %v", CodeNotFound, missErr)
	}
	if _, missParentErr := svc.Update(ctx, child.ID, &UpdateRequest{
		ParentID: optUUID(&missingParent),
		Name:     strPtr("Child"),
		Type:     strPtr(TypeButton),
		Status:   strPtr(StatusActive),
	}); !apperr.HasCode(missParentErr, CodeParentNotFound) {
		t.Fatalf("expected %s on missing update parent, got %v", CodeParentNotFound, missParentErr)
	}

	// Clean leaf then parent delete.
	if err := svc.Delete(ctx, child.ID); err != nil {
		t.Fatalf("delete child: %v", err)
	}
	if err := svc.Delete(ctx, root.ID); err != nil {
		t.Fatalf("delete root: %v", err)
	}
	if err := svc.Delete(ctx, root.ID); !apperr.HasCode(err, CodeNotFound) {
		t.Fatalf("expected %s on second delete, got %v", CodeNotFound, err)
	}
}

func TestPermissionPartialUpdateNormalizationAndSystemGuard(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	svc := NewService(NewRepo(pool))

	prefix := "int_part_" + uuid.NewString()[:8]
	parent, err := svc.Create(ctx, &CreateRequest{Code: prefix + ":parent", Name: "Parent", Type: TypeMenu})
	if err != nil {
		t.Fatalf("create parent: %v", err)
	}
	cleanupPermissions(t, pool, prefix)

	child, err := svc.Create(ctx, &CreateRequest{
		ParentID:  &parent.ID,
		Code:      prefix + ":child",
		Name:      "Child",
		Type:      TypeButton,
		Path:      "/system/child",
		Icon:      "Users",
		SortOrder: 9,
	})
	if err != nil {
		t.Fatalf("create child: %v", err)
	}

	// Partial update keeps omitted fields (including parent_id) unchanged in PostgreSQL.
	updated, err := svc.Update(ctx, child.ID, &UpdateRequest{Name: strPtr("  Renamed  ")})
	if err != nil {
		t.Fatalf("partial update: %v", err)
	}
	if updated.Name != "Renamed" || updated.ParentID == nil || *updated.ParentID != parent.ID ||
		updated.Type != TypeButton || updated.Path != "/system/child" || updated.Icon != "Users" ||
		updated.SortOrder != 9 || updated.Status != StatusActive {
		t.Fatalf("unexpected partial update result: %+v", updated)
	}

	// Uppercase permission code is normalized to lowercase in PostgreSQL.
	upper, err := svc.Create(ctx, &CreateRequest{
		Code: strings.ToUpper(prefix) + ":UPPER",
		Name: "Upper",
		Type: TypeMenu,
	})
	if err != nil {
		t.Fatalf("create uppercase code: %v", err)
	}
	if upper.Code != prefix+":upper" {
		t.Fatalf("expected normalized code %q, got %q", prefix+":upper", upper.Code)
	}

	// System-owned permissions reject disable/delete at the service and SQL layers.
	if _, err := pool.Exec(ctx, `UPDATE permissions SET is_system = TRUE WHERE id = $1`, child.ID); err != nil {
		t.Fatalf("mark child as system: %v", err)
	}
	if _, err := svc.Update(ctx, child.ID, &UpdateRequest{Status: strPtr(StatusDisabled)}); !apperr.HasCode(err, CodeSystemImmutable) {
		t.Fatalf("expected %s on disabling system permission, got %v", CodeSystemImmutable, err)
	}
	if err := svc.Delete(ctx, child.ID); !apperr.HasCode(err, CodeSystemImmutable) {
		t.Fatalf("expected %s on deleting system permission, got %v", CodeSystemImmutable, err)
	}
}

func TestPermissionConcurrentCyclePrevention(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	svc := NewService(NewRepo(pool))

	prefix := "int_cyc_" + uuid.NewString()[:8]
	nodeA, err := svc.Create(ctx, &CreateRequest{Code: prefix + ":a", Name: "Node A", Type: TypeMenu})
	if err != nil {
		t.Fatalf("create A: %v", err)
	}
	nodeB, err := svc.Create(ctx, &CreateRequest{Code: prefix + ":b", Name: "Node B", Type: TypeMenu})
	if err != nil {
		t.Fatalf("create B: %v", err)
	}
	cleanupPermissions(t, pool, prefix)

	// Race A.parent = B against B.parent = A; hierarchy serialization must reject the second move with PERMISSION_CYCLIC_HIERARCHY.
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, 2)

	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_, errs[0] = svc.Update(ctx, nodeA.ID, &UpdateRequest{
			ParentID: optUUID(&nodeB.ID),
			Name:     strPtr("Node A"),
			Type:     strPtr(TypeMenu),
			Status:   strPtr(StatusActive),
		})
	}()
	go func() {
		defer wg.Done()
		<-start
		_, errs[1] = svc.Update(ctx, nodeB.ID, &UpdateRequest{
			ParentID: optUUID(&nodeA.ID),
			Name:     strPtr("Node B"),
			Type:     strPtr(TypeMenu),
			Status:   strPtr(StatusActive),
		})
	}()

	close(start)
	wg.Wait()

	successes := 0
	cycleErrors := 0
	for _, e := range errs {
		if e == nil {
			successes++
		} else if apperr.HasCode(e, CodeCyclicHierarchy) {
			cycleErrors++
		} else {
			t.Fatalf("unexpected error in concurrent cycle race: %v", e)
		}
	}
	if successes != 1 || cycleErrors != 1 {
		t.Fatalf("expected 1 success and 1 %s, got successes=%d cycleErrors=%d errs=%v", CodeCyclicHierarchy, successes, cycleErrors, errs)
	}
}
