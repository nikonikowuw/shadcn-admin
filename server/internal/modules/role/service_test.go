package role

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/role/internal/roledb"
	"tianshu/server/internal/platform/apperr"
)

type stubRoleStore struct {
	roles             map[uuid.UUID]roledb.Role
	perms             map[uuid.UUID][]uuid.UUID
	activePermIDs     []uuid.UUID
	createErr         error
	getErr            error
	listErr           error
	updateErr         error
	deleteErr         error
	deleteRows        int64
	listPermsErr      error
	listActivePermErr error
	setPermsErr       error
}

func newStubRoleStore() *stubRoleStore {
	return &stubRoleStore{
		roles: make(map[uuid.UUID]roledb.Role),
		perms: make(map[uuid.UUID][]uuid.UUID),
	}
}

func (s *stubRoleStore) Create(_ context.Context, arg *roledb.CreateRoleParams) (roledb.Role, error) {
	if s.createErr != nil {
		return roledb.Role{}, s.createErr
	}
	now := time.Now().In(time.FixedZone("CST", 8*3600))
	row := roledb.Role{
		ID:          arg.ID,
		Code:        arg.Code,
		Name:        arg.Name,
		Description: arg.Description,
		IsSystem:    arg.IsSystem,
		Status:      arg.Status,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	s.roles[row.ID] = row
	return row, nil
}

func (s *stubRoleStore) GetByID(_ context.Context, id uuid.UUID) (roledb.Role, error) {
	if s.getErr != nil {
		return roledb.Role{}, s.getErr
	}
	r, ok := s.roles[id]
	if !ok {
		return roledb.Role{}, apperr.NotFound(apperr.CodeNotFound, "not found")
	}
	return r, nil
}

func (s *stubRoleStore) List(_ context.Context) ([]roledb.Role, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	out := make([]roledb.Role, 0, len(s.roles))
	for _, r := range s.roles {
		out = append(out, r)
	}
	return out, nil
}

func (s *stubRoleStore) Update(_ context.Context, arg roledb.UpdateRoleParams) (roledb.Role, error) {
	if s.updateErr != nil {
		return roledb.Role{}, s.updateErr
	}
	r, ok := s.roles[arg.ID]
	if !ok {
		return roledb.Role{}, apperr.NotFound(apperr.CodeNotFound, "not found")
	}
	r.Name = arg.Name
	r.Description = arg.Description
	r.Status = arg.Status
	r.UpdatedAt = time.Now().UTC()
	s.roles[arg.ID] = r
	return r, nil
}

func (s *stubRoleStore) Delete(_ context.Context, id uuid.UUID) (int64, error) {
	if s.deleteErr != nil {
		return 0, s.deleteErr
	}
	if s.deleteRows > 0 {
		return s.deleteRows, nil
	}
	r, ok := s.roles[id]
	if !ok || r.IsSystem {
		return 0, nil
	}
	delete(s.roles, id)
	return 1, nil
}

func (s *stubRoleStore) ListPermissionIDs(_ context.Context, roleID uuid.UUID) ([]uuid.UUID, error) {
	if s.listPermsErr != nil {
		return nil, s.listPermsErr
	}
	ids := s.perms[roleID]
	if ids == nil {
		return []uuid.UUID{}, nil
	}
	return ids, nil
}

func (s *stubRoleStore) ListActivePermissionIDs(_ context.Context) ([]uuid.UUID, error) {
	if s.listActivePermErr != nil {
		return nil, s.listActivePermErr
	}
	if s.activePermIDs == nil {
		return []uuid.UUID{}, nil
	}
	return s.activePermIDs, nil
}

func (s *stubRoleStore) ListPermissionCodesByIDs(_ context.Context, _ []uuid.UUID) ([]string, error) {
	return nil, nil
}

func (s *stubRoleStore) SetPermissions(_ context.Context, roleID uuid.UUID, permissionIDs []uuid.UUID) error {
	if s.setPermsErr != nil {
		return s.setPermsErr
	}
	r, ok := s.roles[roleID]
	if !ok {
		return errNotFound()
	}
	if r.IsSystem {
		return errSystemImmutable()
	}
	s.perms[roleID] = dedupeUUIDs(permissionIDs)
	return nil
}

func TestServiceCreateAndValidation(t *testing.T) {
	ctx := context.Background()
	store := newStubRoleStore()
	svc := NewService(store)

	// Valid creation trims whitespace, defaults status to active, and normalizes timestamps to UTC.
	created, err := svc.Create(ctx, CreateRequest{
		Code:        "  content_editor:v1  ",
		Name:        "  Content Editor  ",
		Description: "  Manages articles  ",
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if created.Code != "content_editor:v1" || created.Name != "Content Editor" || created.Description != "Manages articles" {
		t.Fatalf("unexpected trimmed role: %+v", created)
	}
	if created.Status != StatusActive || created.IsSystem {
		t.Fatalf("unexpected status/is_system: %+v", created)
	}
	if created.CreatedAt.Location() != time.UTC || created.UpdatedAt.Location() != time.UTC {
		t.Fatalf("expected UTC timestamps, got created=%v updated=%v", created.CreatedAt.Location(), created.UpdatedAt.Location())
	}

	// Duplicate conflict maps to ROLE_ALREADY_EXISTS.
	store.createErr = apperr.Conflict(apperr.CodeConflict, "dup")
	if _, err := svc.Create(ctx, CreateRequest{Code: "dup_role", Name: "Dup"}); !apperr.HasCode(err, CodeAlreadyExists) {
		t.Fatalf("expected %s, got %v", CodeAlreadyExists, err)
	}
	store.createErr = nil

	// Invalid codes and whitespace-only names are rejected with VALIDATION_FAILED.
	invalidCases := []CreateRequest{
		{Code: "   ", Name: "Valid"},
		{Code: " a ", Name: "Valid"},
		{Code: "bad code", Name: "Valid"},
		{Code: "valid_code", Name: "   "},
	}
	for _, tc := range invalidCases {
		if _, err := svc.Create(ctx, tc); !apperr.HasCode(err, apperr.CodeValidationFailed) {
			t.Fatalf("Create(%+v): expected %s, got %v", tc, apperr.CodeValidationFailed, err)
		}
	}
}

func TestServiceSystemRoleProtectionAndNotFoundMapping(t *testing.T) {
	ctx := context.Background()
	store := newStubRoleStore()
	svc := NewService(store)

	sysID := uuid.Must(uuid.NewV7())
	store.roles[sysID] = roledb.Role{
		ID:        sysID,
		Code:      "super_admin",
		Name:      "Super Admin",
		IsSystem:  true,
		Status:    StatusActive,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}

	// System role cannot be disabled or deleted or have permissions replaced.
	if _, err := svc.Update(ctx, sysID, UpdateRequest{Name: "Super Admin", Status: StatusDisabled}); !apperr.HasCode(err, CodeSystemImmutable) {
		t.Fatalf("expected %s on disable system role, got %v", CodeSystemImmutable, err)
	}
	if err := svc.Delete(ctx, sysID); !apperr.HasCode(err, CodeSystemImmutable) {
		t.Fatalf("expected %s on delete system role, got %v", CodeSystemImmutable, err)
	}
	if err := svc.SetPermissions(ctx, sysID, []uuid.UUID{uuid.Must(uuid.NewV7())}); !apperr.HasCode(err, CodeSystemImmutable) {
		t.Fatalf("expected %s on set permissions for system role, got %v", CodeSystemImmutable, err)
	}

	// System role display name can still be updated while remaining active.
	updated, err := svc.Update(ctx, sysID, UpdateRequest{Name: "Root Admin", Description: "desc", Status: StatusActive})
	if err != nil {
		t.Fatalf("expected active update on system role to succeed, got %v", err)
	}
	if updated.Name != "Root Admin" {
		t.Fatalf("unexpected updated name: %q", updated.Name)
	}

	// Concurrent deletion during Update maps generic NOT_FOUND from repo.Update to ROLE_NOT_FOUND.
	otherID := uuid.Must(uuid.NewV7())
	store.roles[otherID] = roledb.Role{ID: otherID, Code: "editor", Name: "Editor", Status: StatusActive}
	store.updateErr = apperr.NotFound(apperr.CodeNotFound, "missing")
	if _, err := svc.Update(ctx, otherID, UpdateRequest{Name: "Editor 2", Status: StatusActive}); !apperr.HasCode(err, CodeNotFound) {
		t.Fatalf("expected %s on concurrent update miss, got %v", CodeNotFound, err)
	}
}

func TestServiceGetPermissionsSuperAdminReturnsAllActive(t *testing.T) {
	ctx := context.Background()
	store := newStubRoleStore()
	svc := NewService(store)

	permA := uuid.Must(uuid.NewV7())
	permB := uuid.Must(uuid.NewV7())
	store.activePermIDs = []uuid.UUID{permA, permB}

	// Mixed-case code must still match super_admin case-insensitively.
	superID := uuid.Must(uuid.NewV7())
	store.roles[superID] = roledb.Role{
		ID:       superID,
		Code:     "Super_Admin",
		Name:     "Super Admin",
		IsSystem: true,
		Status:   StatusActive,
	}

	editorID := uuid.Must(uuid.NewV7())
	store.roles[editorID] = roledb.Role{
		ID:     editorID,
		Code:   "editor",
		Name:   "Editor",
		Status: StatusActive,
	}
	store.perms[editorID] = []uuid.UUID{permA}

	gotSuper, err := svc.GetPermissions(ctx, superID)
	if err != nil {
		t.Fatalf("GetPermissions(super_admin) failed: %v", err)
	}
	if len(gotSuper) != 2 || gotSuper[0] != permA || gotSuper[1] != permB {
		t.Fatalf("expected all active permissions for super_admin, got %v", gotSuper)
	}

	gotEditor, err := svc.GetPermissions(ctx, editorID)
	if err != nil {
		t.Fatalf("GetPermissions(editor) failed: %v", err)
	}
	if len(gotEditor) != 1 || gotEditor[0] != permA {
		t.Fatalf("expected assigned permission for editor, got %v", gotEditor)
	}
}

func TestDedupeUUIDs(t *testing.T) {
	a := uuid.Must(uuid.NewV7())
	b := uuid.Must(uuid.NewV7())
	got := dedupeUUIDs([]uuid.UUID{a, b, a, b})
	if len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("unexpected dedupe result: %v", got)
	}
}

type permCodeRoleStore struct {
	*stubRoleStore
	codesByID map[uuid.UUID]string
}

func (s *permCodeRoleStore) ListPermissionCodesByIDs(_ context.Context, ids []uuid.UUID) ([]string, error) {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if code, ok := s.codesByID[id]; ok {
			out = append(out, code)
		}
	}
	return out, nil
}

func TestServicePermissionCeiling(t *testing.T) {
	ctx := context.Background()
	actorID := uuid.New()
	roleID := uuid.Must(uuid.NewV7())
	permRead := uuid.Must(uuid.NewV7())
	permAssign := uuid.Must(uuid.NewV7())

	base := newStubRoleStore()
	base.roles[roleID] = roledb.Role{ID: roleID, Code: "custom", Name: "Custom", Status: StatusActive}
	store := &permCodeRoleStore{
		stubRoleStore: base,
		codesByID: map[uuid.UUID]string{
			permRead:   "user:read",
			permAssign: "user:assign",
		},
	}

	svc := NewService(store).WithPermissionCeiling(func(_ context.Context, _ uuid.UUID) ([]string, error) {
		return []string{"user:read", "role:assign"}, nil
	})
	if err := svc.SetPermissionsForActor(ctx, actorID, roleID, []uuid.UUID{permRead, permAssign}); !apperr.HasCode(err, CodePrivilegeEscalation) {
		t.Fatalf("expected %s, got %v", CodePrivilegeEscalation, err)
	}
	if err := svc.SetPermissionsForActor(ctx, actorID, roleID, []uuid.UUID{permRead}); err != nil {
		t.Fatalf("expected held permission to succeed, got %v", err)
	}

	superSvc := NewService(store).WithPermissionCeiling(func(_ context.Context, _ uuid.UUID) ([]string, error) {
		return []string{"*"}, nil
	})
	if err := superSvc.SetPermissionsForActor(ctx, actorID, roleID, []uuid.UUID{permRead, permAssign}); err != nil {
		t.Fatalf("expected super_admin to bypass ceiling, got %v", err)
	}
}
