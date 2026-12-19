package auth

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/auth/internal/authdb"
)

// countingPermStore extends stubAuthStore with configurable, call-counted
// role and permission lookups to observe cache behaviour.
type countingPermStore struct {
	*stubAuthStore

	mu        sync.Mutex
	roleCalls int
	permCalls int
	roles     []string
	perms     []string
}

func (s *countingPermStore) ListUserRoleCodes(_ context.Context, _ uuid.UUID) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.roleCalls++
	roles := make([]string, len(s.roles))
	copy(roles, s.roles)
	return roles, nil
}

func (s *countingPermStore) ListUserPermissions(_ context.Context, _ uuid.UUID) ([]authdb.ListUserPermissionsRow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.permCalls++
	rows := make([]authdb.ListUserPermissionsRow, 0, len(s.perms))
	for _, code := range s.perms {
		rows = append(rows, authdb.ListUserPermissionsRow{Code: code})
	}
	return rows, nil
}

func (s *countingPermStore) setPerms(perms ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.perms = perms
}

func (s *countingPermStore) setRoles(roles ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.roles = roles
}

func (s *countingPermStore) calls() (roleCalls, permCalls int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.roleCalls, s.permCalls
}

func TestPermissionCacheServesAndInvalidates(t *testing.T) {
	store := &countingPermStore{
		stubAuthStore: &stubAuthStore{},
		roles:         []string{"editor"},
		perms:         []string{"user:read", "role:read"},
	}
	svc, _ := newUnitAuthService(t, store)
	ctx := context.Background()
	userID := uuid.New()

	for range 3 {
		allowed, err := svc.HasPermission(ctx, userID, "user:read")
		if err != nil || !allowed {
			t.Fatalf("expected user:read allowed, got %v err=%v", allowed, err)
		}
	}
	if roleCalls, permCalls := store.calls(); roleCalls != 1 || permCalls != 1 {
		t.Fatalf("expected one repository load for repeated checks, got roles=%d perms=%d", roleCalls, permCalls)
	}

	// Negative results come from the same cached snapshot without extra queries.
	if allowed, err := svc.HasPermission(ctx, userID, "user:delete"); err != nil || allowed {
		t.Fatalf("expected user:delete denied, got %v err=%v", allowed, err)
	}
	if roleCalls, permCalls := store.calls(); roleCalls != 1 || permCalls != 1 {
		t.Fatalf("expected cached negative check, got roles=%d perms=%d", roleCalls, permCalls)
	}

	// Global invalidation after a role/permission mutation forces a fresh load.
	store.setPerms("user:read", "user:delete")
	svc.InvalidateAllPermissions(ctx)
	if allowed, err := svc.HasPermission(ctx, userID, "user:delete"); err != nil || !allowed {
		t.Fatalf("expected reloaded permissions to allow user:delete, got %v err=%v", allowed, err)
	}
	if roleCalls, permCalls := store.calls(); roleCalls != 2 || permCalls != 2 {
		t.Fatalf("expected reload after global invalidation, got roles=%d perms=%d", roleCalls, permCalls)
	}

	// Per-user invalidation after role reassignment reloads only for that user.
	store.setPerms("role:read")
	if invErr := svc.InvalidateUserPermissions(ctx, userID); invErr != nil {
		t.Fatalf("InvalidateUserPermissions: %v", invErr)
	}
	if allowed, err := svc.HasPermission(ctx, userID, "user:delete"); err != nil || allowed {
		t.Fatalf("expected assignment change to revoke user:delete, got %v err=%v", allowed, err)
	}
	if roleCalls, permCalls := store.calls(); roleCalls != 3 || permCalls != 3 {
		t.Fatalf("expected single-user reload, got roles=%d perms=%d", roleCalls, permCalls)
	}

	// Super admin bypasses permission lookups entirely after reload.
	store.setRoles("super_admin")
	svc.InvalidateAllPermissions(ctx)
	if allowed, err := svc.HasPermission(ctx, userID, "anything:at-all"); err != nil || !allowed {
		t.Fatalf("expected super_admin bypass, got %v err=%v", allowed, err)
	}
	if roleCalls, permCalls := store.calls(); roleCalls != 4 || permCalls != 3 {
		t.Fatalf("expected no permission query for super_admin, got roles=%d perms=%d", roleCalls, permCalls)
	}
}

func TestPermissionCacheListCodesSorted(t *testing.T) {
	store := &countingPermStore{
		stubAuthStore: &stubAuthStore{},
		roles:         []string{"editor"},
		perms:         []string{"user:read", "audit:read", "role:read"},
	}
	svc, _ := newUnitAuthService(t, store)
	ctx := context.Background()
	userID := uuid.New()

	codes, err := svc.ListUserPermissionCodes(ctx, userID)
	if err != nil {
		t.Fatalf("ListUserPermissionCodes: %v", err)
	}
	want := []string{"audit:read", "role:read", "user:read"}
	if len(codes) != len(want) {
		t.Fatalf("expected %v, got %v", want, codes)
	}
	for i := range want {
		if codes[i] != want[i] {
			t.Fatalf("expected sorted %v, got %v", want, codes)
		}
	}

	store.setRoles("super_admin")
	svc.InvalidateAllPermissions(ctx)
	codes, err = svc.ListUserPermissionCodes(ctx, userID)
	if err != nil || len(codes) != 1 || codes[0] != "*" {
		t.Fatalf("expected super_admin [\"*\"], got %v err=%v", codes, err)
	}
}

func TestPermissionCacheExpiresAfterTTL(t *testing.T) {
	store := &countingPermStore{
		stubAuthStore: &stubAuthStore{},
		roles:         []string{"editor"},
		perms:         []string{"user:read"},
	}
	svc, _ := newUnitAuthService(t, store)
	ctx := context.Background()
	userID := uuid.New()

	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	svc.permCache.now = func() time.Time { return now }

	if _, err := svc.HasPermission(ctx, userID, "user:read"); err != nil {
		t.Fatalf("HasPermission: %v", err)
	}
	now = now.Add(permissionCacheTTL - time.Second)
	if _, err := svc.HasPermission(ctx, userID, "user:read"); err != nil {
		t.Fatalf("HasPermission within TTL: %v", err)
	}
	if roleCalls, _ := store.calls(); roleCalls != 1 {
		t.Fatalf("expected cache hit within TTL, got %d role loads", roleCalls)
	}

	now = now.Add(2 * time.Second)
	if _, err := svc.HasPermission(ctx, userID, "user:read"); err != nil {
		t.Fatalf("HasPermission after TTL: %v", err)
	}
	if roleCalls, _ := store.calls(); roleCalls != 2 {
		t.Fatalf("expected reload after TTL expiry, got %d role loads", roleCalls)
	}
}
