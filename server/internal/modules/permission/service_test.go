package permission

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/permission/internal/permissiondb"
	"tianshu/server/internal/platform/apperr"
)

type stubPermissionStore struct {
	perms     map[uuid.UUID]permissiondb.Permission
	createErr error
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

func (s *stubPermissionStore) Update(_ context.Context, arg *permissiondb.UpdatePermissionParams) (permissiondb.Permission, error) {
	if s.updateErr != nil {
		return permissiondb.Permission{}, s.updateErr
	}
	existing, ok := s.perms[arg.ID]
	if !ok {
		return permissiondb.Permission{}, errNotFound()
	}
	parentMap := make(map[uuid.UUID]*uuid.UUID, len(s.perms))
	for id, p := range s.perms {
		parentMap[id] = p.ParentID
	}
	if err := validateHierarchy(arg.ID, arg.ParentID, parentMap); err != nil {
		return permissiondb.Permission{}, err
	}
	existing.ParentID = arg.ParentID
	existing.Name = arg.Name
	existing.Type = arg.Type
	existing.Path = arg.Path
	existing.Icon = arg.Icon
	existing.SortOrder = arg.SortOrder
	existing.Status = arg.Status
	existing.UpdatedAt = time.Now().UTC()
	s.perms[arg.ID] = existing
	return existing, nil
}

func (s *stubPermissionStore) Delete(_ context.Context, id uuid.UUID) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	if _, ok := s.perms[id]; !ok {
		return errNotFound()
	}
	for _, p := range s.perms {
		if p.ParentID != nil && *p.ParentID == id {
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

	// Valid creation trims whitespace, defaults status to active, and normalizes timestamps to UTC.
	root, err := svc.Create(ctx, &CreateRequest{
		Code:      "  system:users.read  ",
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
		t.Fatalf("unexpected trimmed DTO: %+v", root)
	}
	if root.Status != StatusActive {
		t.Fatalf("expected default active status, got %q", root.Status)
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

	// Invalid codes, whitespace-only name, and uuid.Nil parent_id return VALIDATION_FAILED.
	nilID := uuid.Nil
	invalidCases := []CreateRequest{
		{Code: "   ", Name: "Valid", Type: TypeMenu},
		{Code: " a ", Name: "Valid", Type: TypeMenu},
		{Code: "bad code", Name: "Valid", Type: TypeMenu},
		{Code: strings.Repeat("a", 101), Name: "Valid", Type: TypeMenu},
		{Code: "valid:code", Name: "   ", Type: TypeMenu},
		{ParentID: &nilID, Code: "valid:code2", Name: "Valid", Type: TypeMenu},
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
	if _, selfErr := svc.Update(ctx, root.ID, &UpdateRequest{ParentID: &root.ID, Name: "System", Type: TypeMenu, Status: StatusActive}); !isAppErrCode(selfErr, CodeCyclicHierarchy) {
		t.Fatalf("expected %s on self-parent, got %v", CodeCyclicHierarchy, selfErr)
	}
	if _, cycleErr := svc.Update(ctx, root.ID, &UpdateRequest{ParentID: &grandchild.ID, Name: "System", Type: TypeMenu, Status: StatusActive}); !isAppErrCode(cycleErr, CodeCyclicHierarchy) {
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
