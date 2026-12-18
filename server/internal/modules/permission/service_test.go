package permission

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/permission/internal/permissiondb"
	"tianshu/server/internal/platform/apperr"
)

func strPtr(v string) *string { return &v }

func optUUID(v *uuid.UUID) OptionalUUID { return OptionalUUID{Set: true, Value: v} }

func isAppErrCode(err error, code string) bool {
	var appErr *apperr.AppError
	return errors.As(err, &appErr) && appErr.Code == code
}

type stubPermissionStore struct {
	perms     map[uuid.UUID]permissiondb.Permission
	createErr error
	getErr    error
	listErr   error
	updateErr error
	deleteErr error
}

func newStubPermissionStore() *stubPermissionStore {
	return &stubPermissionStore{
		perms: make(map[uuid.UUID]permissiondb.Permission),
	}
}

func (s *stubPermissionStore) Create(_ context.Context, arg *permissiondb.CreatePermissionParams) (permissiondb.Permission, error) {
	if s.createErr != nil {
		return permissiondb.Permission{}, s.createErr
	}
	for _, existing := range s.perms {
		if strings.EqualFold(existing.Code, arg.Code) {
			return permissiondb.Permission{}, errAlreadyExists()
		}
	}
	if arg.ParentID != nil {
		if _, ok := s.perms[*arg.ParentID]; !ok {
			return permissiondb.Permission{}, errParentNotFound()
		}
	}
	now := time.Now().In(time.FixedZone("CST", 8*3600))
	row := permissiondb.Permission{
		ID:        arg.ID,
		ParentID:  arg.ParentID,
		Code:      arg.Code,
		Name:      arg.Name,
		Type:      arg.Type,
		Path:      arg.Path,
		Icon:      arg.Icon,
		SortOrder: arg.SortOrder,
		Status:    arg.Status,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.perms[row.ID] = row
	return row, nil
}

func (s *stubPermissionStore) GetByID(_ context.Context, id uuid.UUID) (permissiondb.Permission, error) {
	if s.getErr != nil {
		return permissiondb.Permission{}, s.getErr
	}
	existing, ok := s.perms[id]
	if !ok {
		return permissiondb.Permission{}, errNotFound()
	}
	return existing, nil
}

func (s *stubPermissionStore) ListAll(_ context.Context) ([]permissiondb.Permission, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	out := make([]permissiondb.Permission, 0, len(s.perms))
	for _, p := range s.perms {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b permissiondb.Permission) int {
		if a.SortOrder != b.SortOrder {
			if a.SortOrder < b.SortOrder {
				return -1
			}
			return 1
		}
		if !a.CreatedAt.Equal(b.CreatedAt) {
			if a.CreatedAt.Before(b.CreatedAt) {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ID.String(), b.ID.String())
	})
	return out, nil
}

func (s *stubPermissionStore) Update(_ context.Context, id uuid.UUID, patch *UpdatePatch) (permissiondb.Permission, error) {
	if s.updateErr != nil {
		return permissiondb.Permission{}, s.updateErr
	}
	existing, ok := s.perms[id]
	if !ok {
		return permissiondb.Permission{}, errNotFound()
	}
	parentMap := make(map[uuid.UUID]*uuid.UUID, len(s.perms))
	for pid, p := range s.perms {
		parentMap[pid] = p.ParentID
	}
	if patch.ParentID.Set {
		if err := validateHierarchy(id, patch.ParentID.Value, parentMap); err != nil {
			return permissiondb.Permission{}, err
		}
		existing.ParentID = patch.ParentID.Value
	}
	if existing.IsSystem && patch.Status != nil && *patch.Status == StatusDisabled {
		return permissiondb.Permission{}, errSystemImmutable()
	}
	if patch.Name != nil {
		existing.Name = *patch.Name
	}
	if patch.Type != nil {
		existing.Type = *patch.Type
	}
	if patch.Path != nil {
		existing.Path = *patch.Path
	}
	if patch.Icon != nil {
		existing.Icon = *patch.Icon
	}
	if patch.SortOrder != nil {
		existing.SortOrder = *patch.SortOrder
	}
	if patch.Status != nil {
		existing.Status = *patch.Status
	}
	existing.UpdatedAt = time.Now().UTC()
	s.perms[id] = existing
	return existing, nil
}

func (s *stubPermissionStore) Delete(_ context.Context, id uuid.UUID) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	p, ok := s.perms[id]
	if !ok {
		return errNotFound()
	}
	if p.IsSystem {
		return errSystemImmutable()
	}
	for _, child := range s.perms {
		if child.ParentID != nil && *child.ParentID == id {
			return errHasChildren()
		}
	}
	delete(s.perms, id)
	return nil
}

func TestServiceCreateValidationAndErrors(t *testing.T) {
	ctx := context.Background()
	store := newStubPermissionStore()
	svc := NewService(store)

	// Valid creation trims whitespace, lowercases code, defaults status to active, and normalizes timestamps to UTC.
	root, err := svc.Create(ctx, &CreateRequest{
		Code:      "  System:Users.Read  ",
		Name:      "  User Read  ",
		Type:      TypeMenu,
		Path:      " /system/users ",
		Icon:      " Users ",
		SortOrder: 10,
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if root.Code != "system:users.read" || root.Name != "User Read" || root.Path != "/system/users" || root.Icon != "Users" {
		t.Fatalf("unexpected normalized DTO: %+v", root)
	}
	if root.Type != TypeMenu {
		t.Fatalf("expected type %q, got %q", TypeMenu, root.Type)
	}
	if root.Status != StatusActive {
		t.Fatalf("expected default active status, got %q", root.Status)
	}
	if root.IsSystem {
		t.Fatalf("user-created permission must not be marked as system")
	}
	if root.CreatedAt.Location() != time.UTC || root.UpdatedAt.Location() != time.UTC {
		t.Fatalf("expected UTC timestamps, got created=%v updated=%v", root.CreatedAt.Location(), root.UpdatedAt.Location())
	}

	// Case-insensitive duplicate code returns PERMISSION_ALREADY_EXISTS.
	if _, dupErr := svc.Create(ctx, &CreateRequest{
		Code: "SYSTEM:USERS.READ",
		Name: "Dup",
		Type: TypeButton,
	}); !isAppErrCode(dupErr, CodeAlreadyExists) {
		t.Fatalf("expected %s, got %v", CodeAlreadyExists, dupErr)
	}

	// Missing parent_id returns PERMISSION_PARENT_NOT_FOUND.
	missingParent := uuid.Must(uuid.NewV7())
	if _, pErr := svc.Create(ctx, &CreateRequest{
		ParentID: &missingParent,
		Code:     "user:create",
		Name:     "Create User",
		Type:     TypeButton,
	}); !isAppErrCode(pErr, CodeParentNotFound) {
		t.Fatalf("expected %s, got %v", CodeParentNotFound, pErr)
	}

	// Invalid codes, whitespace-only name, uuid.Nil parent_id, and invalid type/status return VALIDATION_FAILED.
	nilID := uuid.Nil
	invalidCases := []CreateRequest{
		{Code: "   ", Name: "Valid", Type: TypeMenu},
		{Code: " a ", Name: "Valid", Type: TypeMenu},
		{Code: "bad code", Name: "Valid", Type: TypeMenu},
		{Code: strings.Repeat("a", 101), Name: "Valid", Type: TypeMenu},
		{Code: "valid:code", Name: "   ", Type: TypeMenu},
		{Code: "valid:code2", Name: "Valid", Type: "bogus"},
		{Code: "valid:code3", Name: "Valid", Type: TypeMenu, Status: "unknown"},
		{ParentID: &nilID, Code: "valid:code4", Name: "Valid", Type: TypeMenu},
	}
	for i := range invalidCases {
		if _, vErr := svc.Create(ctx, &invalidCases[i]); !isAppErrCode(vErr, apperr.CodeValidationFailed) {
			t.Fatalf("Create(%+v): expected %s, got %v", invalidCases[i], apperr.CodeValidationFailed, vErr)
		}
	}
}

func TestServiceTreeHierarchyCycleAndDelete(t *testing.T) {
	ctx := context.Background()
	store := newStubPermissionStore()
	svc := NewService(store)

	emptyTree, err := svc.ListTree(ctx)
	if err != nil {
		t.Fatalf("ListTree empty failed: %v", err)
	}
	if emptyTree == nil || len(emptyTree) != 0 {
		t.Fatalf("expected non-nil empty tree, got %v", emptyTree)
	}

	root, err := svc.Create(ctx, &CreateRequest{Code: "system", Name: "System", Type: TypeMenu, SortOrder: 1})
	if err != nil {
		t.Fatalf("create root: %v", err)
	}
	child, err := svc.Create(ctx, &CreateRequest{ParentID: &root.ID, Code: "system:users", Name: "Users", Type: TypeMenu, SortOrder: 2})
	if err != nil {
		t.Fatalf("create child: %v", err)
	}
	grandchild, err := svc.Create(ctx, &CreateRequest{ParentID: &child.ID, Code: "user:read", Name: "Read", Type: TypeButton, SortOrder: 1})
	if err != nil {
		t.Fatalf("create grandchild: %v", err)
	}

	tree, err := svc.ListTree(ctx)
	if err != nil {
		t.Fatalf("ListTree failed: %v", err)
	}
	if len(tree) != 1 || len(tree[0].Children) != 1 || len(tree[0].Children[0].Children) != 1 {
		t.Fatalf("unexpected tree structure: %+v", tree)
	}
	if tree[0].Children[0].Children[0].Children == nil {
		t.Fatalf("expected non-nil Children slice on leaf node")
	}

	// Self-parent and multi-hop cycle are rejected with PERMISSION_CYCLIC_HIERARCHY.
	if _, selfErr := svc.Update(ctx, root.ID, &UpdateRequest{
		ParentID: optUUID(&root.ID),
		Name:     strPtr("System"),
		Type:     strPtr(TypeMenu),
		Status:   strPtr(StatusActive),
	}); !isAppErrCode(selfErr, CodeCyclicHierarchy) {
		t.Fatalf("expected %s on self-parent, got %v", CodeCyclicHierarchy, selfErr)
	}
	if _, cycleErr := svc.Update(ctx, root.ID, &UpdateRequest{
		ParentID: optUUID(&grandchild.ID),
		Name:     strPtr("System"),
		Type:     strPtr(TypeMenu),
		Status:   strPtr(StatusActive),
	}); !isAppErrCode(cycleErr, CodeCyclicHierarchy) {
		t.Fatalf("expected %s on multi-hop cycle, got %v", CodeCyclicHierarchy, cycleErr)
	}

	// Delete parent with children fails with PERMISSION_HAS_CHILDREN.
	if delErr := svc.Delete(ctx, child.ID); !isAppErrCode(delErr, CodeHasChildren) {
		t.Fatalf("expected %s, got %v", CodeHasChildren, delErr)
	}

	// Deleting leaf then parent succeeds; deleting missing node returns PERMISSION_NOT_FOUND.
	if delErr := svc.Delete(ctx, grandchild.ID); delErr != nil {
		t.Fatalf("delete grandchild: %v", delErr)
	}
	if delErr := svc.Delete(ctx, grandchild.ID); !isAppErrCode(delErr, CodeNotFound) {
		t.Fatalf("expected %s on missing delete, got %v", CodeNotFound, delErr)
	}
}

func TestServiceUpdatePartialPatchPreservesOmittedFields(t *testing.T) {
	ctx := context.Background()
	store := newStubPermissionStore()
	svc := NewService(store)

	root, err := svc.Create(ctx, &CreateRequest{Code: "system", Name: "System", Type: TypeMenu})
	if err != nil {
		t.Fatalf("create root: %v", err)
	}
	child, err := svc.Create(ctx, &CreateRequest{
		ParentID:  &root.ID,
		Code:      "system:users",
		Name:      "Users",
		Type:      TypeMenu,
		Path:      "/system/users",
		Icon:      "Users",
		SortOrder: 7,
	})
	if err != nil {
		t.Fatalf("create child: %v", err)
	}

	// PATCH with only name must keep parent, type, path, icon, sort_order, and status intact.
	updated, err := svc.Update(ctx, child.ID, &UpdateRequest{Name: strPtr("  Members  ")})
	if err != nil {
		t.Fatalf("partial update failed: %v", err)
	}
	if updated.Name != "Members" {
		t.Fatalf("expected trimmed name, got %q", updated.Name)
	}
	if updated.ParentID == nil || *updated.ParentID != root.ID {
		t.Fatalf("expected parent %s to be preserved, got %v", root.ID, updated.ParentID)
	}
	if updated.Type != TypeMenu || updated.Path != "/system/users" || updated.Icon != "Users" || updated.SortOrder != 7 || updated.Status != StatusActive {
		t.Fatalf("unexpected partial update result: %+v", updated)
	}

	// Explicit parent_id: null promotes the node to a root.
	promoted, err := svc.Update(ctx, child.ID, &UpdateRequest{ParentID: optUUID(nil)})
	if err != nil {
		t.Fatalf("promote to root failed: %v", err)
	}
	if promoted.ParentID != nil {
		t.Fatalf("expected nil parent after explicit null, got %v", promoted.ParentID)
	}

	// Invalid enum values are rejected at the service layer as well.
	if _, badType := svc.Update(ctx, child.ID, &UpdateRequest{Type: strPtr("bogus")}); !isAppErrCode(badType, apperr.CodeValidationFailed) {
		t.Fatalf("expected %s for invalid type, got %v", apperr.CodeValidationFailed, badType)
	}
	if _, badStatus := svc.Update(ctx, child.ID, &UpdateRequest{Status: strPtr("bogus")}); !isAppErrCode(badStatus, apperr.CodeValidationFailed) {
		t.Fatalf("expected %s for invalid status, got %v", apperr.CodeValidationFailed, badStatus)
	}
}

func TestServiceSystemPermissionImmutable(t *testing.T) {
	ctx := context.Background()
	store := newStubPermissionStore()
	svc := NewService(store)

	sysID := uuid.Must(uuid.NewV7())
	store.perms[sysID] = permissiondb.Permission{
		ID:       sysID,
		Code:     "system:core",
		Name:     "Core",
		Type:     TypeMenu,
		Status:   StatusActive,
		IsSystem: true,
	}

	// Disabling a system permission is forbidden.
	if _, err := svc.Update(ctx, sysID, &UpdateRequest{Status: strPtr(StatusDisabled)}); !isAppErrCode(err, CodeSystemImmutable) {
		t.Fatalf("expected %s on disabling system permission, got %v", CodeSystemImmutable, err)
	}
	// Renaming remains allowed for system permissions.
	renamed, err := svc.Update(ctx, sysID, &UpdateRequest{Name: strPtr("Core Renamed")})
	if err != nil || renamed.Name != "Core Renamed" {
		t.Fatalf("expected system permission rename to succeed, got dto=%+v err=%v", renamed, err)
	}
	// Deleting a system permission is forbidden.
	if err := svc.Delete(ctx, sysID); !isAppErrCode(err, CodeSystemImmutable) {
		t.Fatalf("expected %s on deleting system permission, got %v", CodeSystemImmutable, err)
	}
}

func TestServiceListTreeRejectsCorruptHierarchy(t *testing.T) {
	ctx := context.Background()

	// Orphan node whose parent_id references a missing row must not be silently promoted to root.
	orphanStore := newStubPermissionStore()
	missingParent := uuid.Must(uuid.NewV7())
	orphanID := uuid.Must(uuid.NewV7())
	orphanStore.perms[orphanID] = permissiondb.Permission{
		ID:       orphanID,
		ParentID: &missingParent,
		Code:     "orphan",
		Name:     "Orphan",
		Type:     TypeMenu,
		Status:   StatusActive,
	}
	if _, err := NewService(orphanStore).ListTree(ctx); !isAppErrCode(err, apperr.CodeInternal) {
		t.Fatalf("expected %s for orphan node, got %v", apperr.CodeInternal, err)
	}

	// Cyclic data has no root and must fail loudly instead of dropping nodes from the response.
	cycleStore := newStubPermissionStore()
	idA := uuid.Must(uuid.NewV7())
	idB := uuid.Must(uuid.NewV7())
	cycleStore.perms[idA] = permissiondb.Permission{ID: idA, ParentID: &idB, Code: "cycle:a", Name: "A", Type: TypeMenu, Status: StatusActive}
	cycleStore.perms[idB] = permissiondb.Permission{ID: idB, ParentID: &idA, Code: "cycle:b", Name: "B", Type: TypeMenu, Status: StatusActive}
	if _, err := NewService(cycleStore).ListTree(ctx); !isAppErrCode(err, apperr.CodeInternal) {
		t.Fatalf("expected %s for cyclic hierarchy, got %v", apperr.CodeInternal, err)
	}
}

func TestValidateHierarchyGuardsPreExistingCycle(t *testing.T) {
	idA := uuid.Must(uuid.NewV7())
	idB := uuid.Must(uuid.NewV7())
	idC := uuid.Must(uuid.NewV7())

	// Pre-existing cycle A <-> B must terminate rather than loop forever when checking C -> A.
	parentMap := map[uuid.UUID]*uuid.UUID{
		idA: &idB,
		idB: &idA,
		idC: nil,
	}
	if err := validateHierarchy(idC, &idA, parentMap); !isAppErrCode(err, CodeCyclicHierarchy) {
		t.Fatalf("expected %s on pre-existing cycle, got %v", CodeCyclicHierarchy, err)
	}
}
