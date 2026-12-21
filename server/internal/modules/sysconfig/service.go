package sysconfig

import (
	"context"
	"io"
	"sync"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/sysconfig/internal/sysconfigdb"
	"tianshu/server/internal/platform/apperr"
)

// Store defines the persistence contract required by Service.
type Store interface {
	ListConfigs(ctx context.Context, group, search string) ([]ConfigDTO, error)
	ListConfigGroups(ctx context.Context) ([]string, error)
	ListPublicConfigs(ctx context.Context) ([]PublicConfigDTO, error)
	GetConfigByID(ctx context.Context, id uuid.UUID) (ConfigDTO, error)
	GetConfigByKey(ctx context.Context, key string) (ConfigDTO, error)
	CreateConfig(ctx context.Context, arg *sysconfigdb.CreateConfigParams) (ConfigDTO, error)
	UpdateConfig(ctx context.Context, arg *sysconfigdb.UpdateConfigParams) (ConfigDTO, error)
	DeleteConfig(ctx context.Context, id uuid.UUID) (int64, error)

	ListDictTypes(ctx context.Context, search, status string) ([]DictTypeDTO, error)
	GetDictTypeByID(ctx context.Context, id uuid.UUID) (DictTypeDTO, error)
	GetDictTypeByCode(ctx context.Context, code string) (DictTypeDTO, error)
	CreateDictType(ctx context.Context, arg *sysconfigdb.CreateDictTypeParams) (DictTypeDTO, error)
	UpdateDictType(ctx context.Context, arg *sysconfigdb.UpdateDictTypeParams) (DictTypeDTO, error)
	DeleteDictType(ctx context.Context, id uuid.UUID) (int64, error)

	ListDictItemsByType(ctx context.Context, typeID uuid.UUID) ([]DictItemDTO, error)
	GetDictItemByID(ctx context.Context, id uuid.UUID) (DictItemDTO, error)
	CreateDictItem(ctx context.Context, arg *sysconfigdb.CreateDictItemParams) (DictItemDTO, error)
	UpdateDictItem(ctx context.Context, arg *sysconfigdb.UpdateDictItemParams) (DictItemDTO, error)
	DeleteDictItem(ctx context.Context, id uuid.UUID) (int64, error)
}

// SiteLogoMeta holds safe metadata for the active custom site logo without opening its byte stream.
type SiteLogoMeta struct {
	FileID       uuid.UUID
	OriginalName string
	MIMEType     string
	SizeBytes    int64
	SHA256       string
}

// SiteLogoStream holds an open site logo image stream and its safe metadata.
type SiteLogoStream struct {
	FileID       uuid.UUID
	OriginalName string
	MIMEType     string
	SizeBytes    int64
	SHA256       string
	Reader       io.ReadCloser
}

// LogoManager abstracts site logo file persistence without coupling sysconfig to storage internals.
type LogoManager interface {
	UploadLogo(ctx context.Context, actorID uuid.UUID, filename string, r io.Reader) (uuid.UUID, error)
	GetLogoMeta(ctx context.Context, fileID uuid.UUID) (SiteLogoMeta, error)
	OpenLogo(ctx context.Context, fileID uuid.UUID) (SiteLogoStream, error)
	MaxLogoBytes(ctx context.Context) int64
	SoftDeleteLogo(ctx context.Context, fileID uuid.UUID)
}

// Service implements validation, system-entry protection, caching,
// and CRUD for system configs and dictionaries.
type Service struct {
	repo     Store
	logo     LogoManager
	cacheMu  sync.RWMutex
	cache    configCache
	cacheTTL time.Duration
	now      func() time.Time
}

// NewService constructs a sysconfig Service.
func NewService(repo Store) *Service {
	return &Service{
		repo: repo,
		cache: configCache{
			byKey: make(map[string]cachedConfigEntry),
		},
		cacheTTL: defaultCacheTTL,
		now:      time.Now,
	}
}

// WithLogoManager attaches an optional site logo storage adapter to Service.
func (s *Service) WithLogoManager(mgr LogoManager) *Service {
	s.logo = mgr
	return s
}

// MaxLogoBytes returns the maximum allowed logo image size in bytes, or 0 if disabled.
func (s *Service) MaxLogoBytes(ctx context.Context) int64 {
	if s.logo == nil {
		return 0
	}
	return s.logo.MaxLogoBytes(ctx)
}

// LookupConfigKeyByID returns the config key for id when found (used by audit middleware).
func (s *Service) LookupConfigKeyByID(ctx context.Context, id uuid.UUID) (string, bool) {
	item, err := s.repo.GetConfigByID(ctx, id)
	if err != nil {
		return "", false
	}
	return item.Key, true
}

// GetConfigByKey retrieves a single parameter by key (useful for downstream modules).
func (s *Service) GetConfigByKey(ctx context.Context, key string) (ConfigDTO, error) {
	item, err := s.repo.GetConfigByKey(ctx, keyTrimLower(key))
	if err != nil {
		if apperr.HasCode(err, apperr.CodeNotFound) {
			return ConfigDTO{}, errConfigNotFound()
		}
		return ConfigDTO{}, err
	}
	return item, nil
}

type configLocker interface {
	WithConfigLock(ctx context.Context, fn func(s Store) error) error
}

func (s *Service) withConfigLock(ctx context.Context, fn func(store Store) error) error {
	if locker, ok := s.repo.(configLocker); ok {
		return locker.WithConfigLock(ctx, fn)
	}
	return fn(s.repo)
}
