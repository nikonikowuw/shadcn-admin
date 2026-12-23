package auth

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	permissionCacheTTL        = 30 * time.Second
	permissionCacheMaxEntries = 10000
)

// cachedPermissionSet is an immutable snapshot of a user's effective permissions.
type cachedPermissionSet struct {
	active       bool
	isSuperAdmin bool
	codes        map[string]struct{}
	version      int64
	expiresAt    time.Time
}

// permissionCache stores bounded snapshots tagged with their database version.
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

func (c *permissionCache) get(userID uuid.UUID, version int64) (cachedPermissionSet, bool) {
	if c == nil {
		return cachedPermissionSet{}, false
	}
	c.mu.RLock()
	entry, ok := c.entries[userID]
	c.mu.RUnlock()
	if !ok || entry.version != version {
		return cachedPermissionSet{}, false
	}
	now := c.now()
	if now.Before(entry.expiresAt) {
		return entry, true
	}
	c.mu.Lock()
	if current, exists := c.entries[userID]; exists && current.version == entry.version && current.expiresAt.Equal(entry.expiresAt) {
		delete(c.entries, userID)
	}
	c.mu.Unlock()
	return cachedPermissionSet{}, false
}

func (c *permissionCache) set(userID uuid.UUID, version int64, entry cachedPermissionSet) {
	if c == nil {
		return
	}
	entry.version = version
	entry.expiresAt = c.now().Add(permissionCacheTTL)
	c.mu.Lock()
	defer c.mu.Unlock()
	// 慢查询不能用旧版本覆盖较新的快照。
	if current, ok := c.entries[userID]; ok && current.version > version {
		return
	}
	if _, exists := c.entries[userID]; !exists && len(c.entries) >= permissionCacheMaxEntries {
		now := c.now()
		for id, cached := range c.entries {
			if !now.Before(cached.expiresAt) {
				delete(c.entries, id)
			}
		}
		if len(c.entries) >= permissionCacheMaxEntries {
			var oldestID uuid.UUID
			var oldestExpiry time.Time
			first := true
			for id, cached := range c.entries {
				if first || cached.expiresAt.Before(oldestExpiry) {
					oldestID = id
					oldestExpiry = cached.expiresAt
					first = false
				}
			}
			if !first {
				delete(c.entries, oldestID)
			}
		}
	}
	c.entries[userID] = entry
}

// permissionSet returns the cached permission snapshot for userID, loading it
// from the repository on a cache miss. The returned set is immutable.
func (s *Service) permissionSet(ctx context.Context, userID uuid.UUID) (cachedPermissionSet, error) {
	var version int64
	if versionStore, ok := s.repo.(interface {
		GetAuthzCacheVersion(context.Context) (int64, error)
	}); ok {
		// 每次读取共享版本，避免已提交的撤销在其他副本延后生效。
		current, err := versionStore.GetAuthzCacheVersion(ctx)
		if err != nil {
			return cachedPermissionSet{}, err
		}
		version = current
	}
	if entry, ok := s.permCache.get(userID, version); ok {
		return entry, nil
	}

	entry := cachedPermissionSet{active: true}
	if statusStore, ok := s.repo.(interface {
		IsUserActive(context.Context, uuid.UUID) (bool, error)
	}); ok {
		active, err := statusStore.IsUserActive(ctx, userID)
		if err != nil {
			return cachedPermissionSet{}, err
		}
		if !active {
			entry.active = false
			s.permCache.set(userID, version, entry)
			return entry, nil
		}
	}
	roles, err := s.repo.ListUserRoleCodes(ctx, userID)
	if err != nil {
		return cachedPermissionSet{}, err
	}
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
	s.permCache.set(userID, version, entry)
	return entry, nil
}
