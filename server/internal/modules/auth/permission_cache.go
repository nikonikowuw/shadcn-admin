package auth

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	permissionCacheTTL        = 30 * time.Second
	permissionVersionTTL      = 2 * time.Second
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

// permissionCache keeps bounded local snapshots. A shared database version clears
// entries after mutations from any server replica, checked at most once per
// permissionVersionTTL so hot requests avoid per-call database round-trips.
type permissionCache struct {
	mu               sync.RWMutex
	entries          map[uuid.UUID]cachedPermissionSet
	now              func() time.Time
	version          int64
	hasVersion       bool
	versionExpiresAt time.Time
}

func newPermissionCache() *permissionCache {
	return &permissionCache{
		entries: make(map[uuid.UUID]cachedPermissionSet),
		now:     time.Now,
	}
}

func (c *permissionCache) cachedVersion() (int64, bool) {
	if c == nil {
		return 0, false
	}
	c.mu.RLock()
	has := c.hasVersion
	version := c.version
	expiresAt := c.versionExpiresAt
	c.mu.RUnlock()
	if !has || !c.now().Before(expiresAt) {
		return 0, false
	}
	return version, true
}

func (c *permissionCache) setVersion(version int64) {
	if c == nil {
		return
	}
	expiresAt := c.now().Add(permissionVersionTTL)
	c.mu.Lock()
	if !c.hasVersion || c.version != version {
		clear(c.entries)
		c.version = version
		c.hasVersion = true
	}
	c.versionExpiresAt = expiresAt
	c.mu.Unlock()
}

func (c *permissionCache) invalidateVersion() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.hasVersion = false
	c.versionExpiresAt = time.Time{}
	c.mu.Unlock()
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
	if c.hasVersion && c.version != version {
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
	var version int64
	if versionStore, ok := s.repo.(interface {
		GetAuthzCacheVersion(context.Context) (int64, error)
	}); ok {
		if cachedVer, fresh := s.permCache.cachedVersion(); fresh {
			version = cachedVer
		} else {
			current, err := versionStore.GetAuthzCacheVersion(ctx)
			if err != nil {
				return cachedPermissionSet{}, err
			}
			version = current
			s.permCache.setVersion(version)
		}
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

func (s *Service) bumpAuthzVersion(ctx context.Context) error {
	versionStore, ok := s.repo.(interface {
		BumpAuthzCacheVersion(context.Context) error
	})
	if !ok {
		return nil
	}
	bumpCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	return versionStore.BumpAuthzCacheVersion(bumpCtx)
}

// InvalidateUserPermissions drops the cached permission set for userID and
// publishes a shared version so other replicas discard their snapshots.
func (s *Service) InvalidateUserPermissions(ctx context.Context, userID uuid.UUID) error {
	s.permCache.delete(userID)
	s.permCache.invalidateVersion()
	return s.bumpAuthzVersion(ctx)
}

// InvalidateAllPermissions clears local snapshots and advances the shared version.
func (s *Service) InvalidateAllPermissions(ctx context.Context) {
	s.permCache.clear()
	s.permCache.invalidateVersion()
	if err := s.bumpAuthzVersion(ctx); err != nil {
		s.log.WarnContext(ctx, "permission cache version update failed", slog.Any("error", err))
	}
}
