package auth

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
)

// permissionCacheTTL bounds staleness for role/permission lookups that bypass
// explicit invalidation (for example a role edited directly in SQL).
const permissionCacheTTL = 30 * time.Second

// cachedPermissionSet is an immutable snapshot of a user's effective permissions.
type cachedPermissionSet struct {
	isSuperAdmin bool
	codes        map[string]struct{}
	expiresAt    time.Time
}

// permissionCache is a small TTL cache that removes the two-query permission
// lookup from every RBAC-checked request. Explicit hooks invalidate entries on
// role, permission, and user mutations so revocation stays immediate.
type permissionCache struct {
	mu      sync.RWMutex
	entries map[uuid.UUID]cachedPermissionSet
	now     func() time.Time
}

func newPermissionCache() *permissionCache {
	return &permissionCache{
		entries: make(map[uuid.UUID]cachedPermissionSet),
		now:     time.Now,
	}
}

func (c *permissionCache) get(userID uuid.UUID) (cachedPermissionSet, bool) {
	if c == nil {
		return cachedPermissionSet{}, false
	}
	c.mu.RLock()
	entry, ok := c.entries[userID]
	c.mu.RUnlock()
	if !ok || !c.now().Before(entry.expiresAt) {
		return cachedPermissionSet{}, false
	}
	return entry, true
}

func (c *permissionCache) set(userID uuid.UUID, entry cachedPermissionSet) {
	if c == nil {
		return
	}
	entry.expiresAt = c.now().Add(permissionCacheTTL)
	c.mu.Lock()
	c.entries[userID] = entry
	c.mu.Unlock()
}

func (c *permissionCache) delete(userID uuid.UUID) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.entries, userID)
	c.mu.Unlock()
}

func (c *permissionCache) clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	clear(c.entries)
	c.mu.Unlock()
}

// permissionSet returns the cached permission snapshot for userID, loading it
// from the repository on a cache miss. The returned set is immutable.
func (s *Service) permissionSet(ctx context.Context, userID uuid.UUID) (cachedPermissionSet, error) {
	if entry, ok := s.permCache.get(userID); ok {
		return entry, nil
	}

	roles, err := s.repo.ListUserRoleCodes(ctx, userID)
	if err != nil {
		return cachedPermissionSet{}, err
	}
	entry := cachedPermissionSet{}
	for _, code := range roles {
		if code == "super_admin" {
			entry.isSuperAdmin = true
			break
		}
	}
	if !entry.isSuperAdmin {
		perms, permErr := s.repo.ListUserPermissions(ctx, userID)
		if permErr != nil {
			return cachedPermissionSet{}, permErr
		}
		entry.codes = make(map[string]struct{}, len(perms))
		for i := range perms {
			entry.codes[perms[i].Code] = struct{}{}
		}
	}
	s.permCache.set(userID, entry)
	return entry, nil
}

// InvalidateUserPermissions drops the cached permission set for userID.
// Its signature matches the user module hooks so wiring needs no adapter.
func (s *Service) InvalidateUserPermissions(_ context.Context, userID uuid.UUID) error {
	s.permCache.delete(userID)
	return nil
}

// InvalidateAllPermissions clears every cached permission set after role or
// permission catalog mutations.
func (s *Service) InvalidateAllPermissions(_ context.Context) {
	s.permCache.clear()
}
