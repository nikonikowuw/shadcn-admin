package sysconfig

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/sysconfig/internal/sysconfigdb"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/security"
)

var (
	configKeyPattern    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{1,99}$`)
	dictCodePattern     = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:-]{1,63}$`)
	strictNumberPattern = regexp.MustCompile(`^-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?$`)

	sensitiveSingleSegments = map[string]struct{}{
		"secret":           {},
		"secrets":          {},
		"token":            {},
		"tokens":           {},
		"apikey":           {},
		"apikeys":          {},
		"secretkey":        {},
		"secretkeys":       {},
		"accesskey":        {},
		"accesskeys":       {},
		"signingkey":       {},
		"signingkeys":      {},
		"masterkey":        {},
		"masterkeys":       {},
		"encryptionkey":    {},
		"encryptionkeys":   {},
		"authkey":          {},
		"authkeys":         {},
		"webhooksecret":    {},
		"webhooksecrets":   {},
		"sshkey":           {},
		"sshkeys":          {},
		"bearer":           {},
		"passphrase":       {},
		"dsn":              {},
		"connstring":       {},
		"connectionstring": {},
		"databaseurl":      {},
		"dburl":            {},
		"redisurl":         {},
		"credential":       {},
		"credentials":      {},
		"jwt":              {},
		"privatekey":       {},
		"privatekeys":      {},
		"clientsecret":     {},
		"clientsecrets":    {},
	}
	sensitivePairSegments = map[string]struct{}{
		"api:key":           {},
		"api:keys":          {},
		"private:key":       {},
		"private:keys":      {},
		"access:key":        {},
		"access:keys":       {},
		"secret:key":        {},
		"secret:keys":       {},
		"client:secret":     {},
		"client:secrets":    {},
		"signing:key":       {},
		"signing:keys":      {},
		"master:key":        {},
		"master:keys":       {},
		"encryption:key":    {},
		"encryption:keys":   {},
		"auth:key":          {},
		"auth:keys":         {},
		"webhook:secret":    {},
		"webhook:secrets":   {},
		"ssh:key":           {},
		"ssh:keys":          {},
		"conn:string":       {},
		"connection:string": {},
		"database:url":      {},
		"db:url":            {},
		"redis:url":         {},
	}
	passwordSegments = map[string]struct{}{
		"password":  {},
		"passwords": {},
		"passwd":    {},
		"pwd":       {},
	}
	passwordPolicyQualifiers = map[string]struct{}{
		"min":        {},
		"max":        {},
		"length":     {},
		"policy":     {},
		"ttl":        {},
		"expire":     {},
		"expiry":     {},
		"age":        {},
		"history":    {},
		"complexity": {},
		"rules":      {},
	}
	passwordValueQualifiers = map[string]struct{}{
		"default": {},
		"value":   {},
		"raw":     {},
		"hash":    {},
		"plain":   {},
	}
)

func splitConfigKeyParts(key string) []string {
	raw := strings.TrimSpace(key)
	if raw == "" {
		return nil
	}
	rawParts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '.' || r == '_' || r == '-' || r == ':'
	})
	parts := make([]string, 0, len(rawParts))
	for _, seg := range rawParts {
		runes := []rune(seg)
		start := 0
		for i := 1; i < len(runes); i++ {
			prev := runes[i-1]
			curr := runes[i]
			nextIsLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			// Split on lower/digit -> Upper (smtpPassword, v2Token) and ACRONYM -> Word (HTTPAuthKey).
			isBoundary := (unicode.IsUpper(curr) && (unicode.IsLower(prev) || unicode.IsDigit(prev))) ||
				(unicode.IsUpper(curr) && unicode.IsUpper(prev) && nextIsLower)
			if isBoundary {
				parts = append(parts, strings.ToLower(string(runes[start:i])))
				start = i
			}
		}
		if start < len(runes) {
			parts = append(parts, strings.ToLower(string(runes[start:])))
		}
	}
	return parts
}

// IsSensitiveKey reports whether a configuration key likely holds credentials or secrets
// and must therefore be blocked from public exposure and redacted in audit logs.
// Policy knobs such as "security.password_min_length" are intentionally allowed.
func IsSensitiveKey(key string) bool {
	parts := splitConfigKeyParts(key)
	if len(parts) == 0 {
		return false
	}
	hasPassword := false
	hasPolicyQualifier := false
	hasValueQualifier := false
	for i, part := range parts {
		if _, ok := sensitiveSingleSegments[part]; ok {
			return true
		}
		if i+1 < len(parts) {
			if _, ok := sensitivePairSegments[part+":"+parts[i+1]]; ok {
				return true
			}
		}
		if _, ok := passwordSegments[part]; ok {
			hasPassword = true
		}
		if _, ok := passwordPolicyQualifiers[part]; ok {
			hasPolicyQualifier = true
		}
		if _, ok := passwordValueQualifiers[part]; ok {
			hasValueQualifier = true
		}
	}
	return hasPassword && (!hasPolicyQualifier || hasValueQualifier)
}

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
	ListActiveDictItemsByTypeCode(ctx context.Context, code string) ([]DictItemDTO, error)
	GetDictItemByID(ctx context.Context, id uuid.UUID) (DictItemDTO, error)
	CreateDictItem(ctx context.Context, arg *sysconfigdb.CreateDictItemParams) (DictItemDTO, error)
	UpdateDictItem(ctx context.Context, arg *sysconfigdb.UpdateDictItemParams) (DictItemDTO, error)
	DeleteDictItem(ctx context.Context, id uuid.UUID) (int64, error)
}

const (
	defaultCacheTTL    = 30 * time.Second
	maxCachedKeyCounts = 256
)

type cachedConfigEntry struct {
	found     bool
	value     string
	expiresAt time.Time
}

type configCache struct {
	pubLoaded    bool
	pubExpiresAt time.Time
	gen          uint64
	pubItems     []PublicConfigDTO
	pubETag      string
	byKey        map[string]cachedConfigEntry
}

// Service implements validation, system-entry protection, caching,
// and CRUD for system configs and dictionaries.
type Service struct {
	repo     Store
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

func (s *Service) invalidateCache() {
	s.cacheMu.Lock()
	s.cache.pubLoaded = false
	s.cache.pubExpiresAt = time.Time{}
	s.cache.pubItems = nil
	s.cache.pubETag = ""
	s.cache.byKey = make(map[string]cachedConfigEntry)
	s.cache.gen++
	s.cacheMu.Unlock()
}

// ListConfigs returns parameters matching optional filters.
func (s *Service) ListConfigs(ctx context.Context, group, search string) ([]ConfigDTO, error) {
	return s.repo.ListConfigs(ctx, strings.ToLower(strings.TrimSpace(group)), strings.TrimSpace(search))
}

// ListConfigGroups returns all distinct parameter group names.
func (s *Service) ListConfigGroups(ctx context.Context) ([]string, error) {
	return s.repo.ListConfigGroups(ctx)
}

// ListPublicConfigs returns parameters marked public for unauthenticated consumers.
func (s *Service) ListPublicConfigs(ctx context.Context) ([]PublicConfigDTO, error) {
	items, _, err := s.ListPublicConfigsCached(ctx)
	return items, err
}

// ListPublicConfigsCached returns cached public parameters along with their ETag.
// A generation counter prevents a stale in-flight database read from repopulating
// the cache after a concurrent write invalidates it, and a short TTL bounds drift
// across horizontally scaled instances.
func (s *Service) ListPublicConfigsCached(ctx context.Context) ([]PublicConfigDTO, string, error) {
	now := s.now()
	s.cacheMu.RLock()
	if s.cache.pubLoaded && now.Before(s.cache.pubExpiresAt) {
		items := slices.Clone(s.cache.pubItems)
		etag := s.cache.pubETag
		s.cacheMu.RUnlock()
		return items, etag, nil
	}
	gen := s.cache.gen
	s.cacheMu.RUnlock()

	items, err := s.repo.ListPublicConfigs(ctx)
	if err != nil {
		return nil, "", err
	}
	if items == nil {
		items = []PublicConfigDTO{}
	}
	etag := computePublicConfigsETag(items)

	s.cacheMu.Lock()
	if s.cache.gen == gen {
		s.cache.pubLoaded = true
		s.cache.pubExpiresAt = s.now().Add(s.cacheTTL)
		s.cache.pubItems = slices.Clone(items)
		s.cache.pubETag = etag
	}
	s.cacheMu.Unlock()

	return items, etag, nil
}

func computePublicConfigsETag(items []PublicConfigDTO) string {
	if items == nil {
		items = []PublicConfigDTO{}
	}
	h := sha256.New()
	enc := json.NewEncoder(h)
	// Hash the actual HTTP response representation so envelope changes invalidate cached 304 responses.
	if err := enc.Encode(PublicConfigListResponse{Items: items}); err != nil {
		return ""
	}
	return fmt.Sprintf("%q", hex.EncodeToString(h.Sum(nil)[:16]))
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
	item, err := s.repo.GetConfigByKey(ctx, strings.TrimSpace(key))
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return ConfigDTO{}, errConfigNotFound()
		}
		return ConfigDTO{}, err
	}
	return item, nil
}

func (s *Service) lookupRawCached(ctx context.Context, key string) (value string, found bool, err error) {
	norm := strings.ToLower(strings.TrimSpace(key))
	now := s.now()
	s.cacheMu.RLock()
	if entry, ok := s.cache.byKey[norm]; ok && now.Before(entry.expiresAt) {
		s.cacheMu.RUnlock()
		return entry.value, entry.found, nil
	}
	gen := s.cache.gen
	s.cacheMu.RUnlock()

	item, err := s.repo.GetConfigByKey(ctx, norm)
	var entry cachedConfigEntry
	if err != nil {
		if !isAppErrCode(err, apperr.CodeNotFound) {
			return "", false, err
		}
		entry = cachedConfigEntry{found: false}
	} else {
		entry = cachedConfigEntry{found: true, value: item.Value}
	}

	s.cacheMu.Lock()
	if s.cache.gen == gen {
		writeTime := s.now()
		entry.expiresAt = writeTime.Add(s.cacheTTL)
		if s.cache.byKey == nil {
			s.cache.byKey = make(map[string]cachedConfigEntry)
		}
		// Bound memory even if callers pass dynamic or nonexistent keys.
		if len(s.cache.byKey) >= maxCachedKeyCounts {
			for k, v := range s.cache.byKey {
				if !writeTime.Before(v.expiresAt) {
					delete(s.cache.byKey, k)
				}
			}
			if len(s.cache.byKey) >= maxCachedKeyCounts {
				s.cache.byKey = make(map[string]cachedConfigEntry)
			}
		}
		s.cache.byKey[norm] = entry
	}
	s.cacheMu.Unlock()

	return entry.value, entry.found, nil
}

// LookupString returns a cached string parameter value, distinguishing missing keys from DB errors.
func (s *Service) LookupString(ctx context.Context, key string) (value string, found bool, err error) {
	val, ok, err := s.lookupRawCached(ctx, key)
	if err != nil || !ok {
		return "", false, err
	}
	if strings.TrimSpace(val) == "" {
		return "", false, nil
	}
	return val, true, nil
}

// LookupBool returns a cached boolean parameter value, distinguishing missing/invalid keys from DB errors.
func (s *Service) LookupBool(ctx context.Context, key string) (value, found bool, err error) {
	val, ok, err := s.lookupRawCached(ctx, key)
	if err != nil || !ok {
		return false, false, err
	}
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "true":
		return true, true, nil
	case "false":
		return false, true, nil
	default:
		return false, false, nil
	}
}

// LookupInt returns a cached integer parameter value, distinguishing missing/invalid keys from DB errors.
func (s *Service) LookupInt(ctx context.Context, key string) (value int, found bool, err error) {
	val, ok, err := s.lookupRawCached(ctx, key)
	if err != nil || !ok {
		return 0, false, err
	}
	n, parseErr := strconv.Atoi(strings.TrimSpace(val))
	if parseErr != nil {
		// Malformed stored integer is treated as absent so callers apply their default policy.
		return 0, false, nil //nolint:nilerr // parse failure intentionally maps to found=false
	}
	return n, true, nil
}

// CreateConfig validates and creates a new dynamic parameter.
func (s *Service) CreateConfig(ctx context.Context, req *CreateConfigRequest) (ConfigDTO, error) {
	key := strings.TrimSpace(req.Key)
	if !configKeyPattern.MatchString(key) {
		return ConfigDTO{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "key", Tag: "pattern"}})
	}
	if req.IsPublic && IsSensitiveKey(key) {
		return ConfigDTO{}, errConfigSensitivePublic()
	}
	valueType := strings.ToLower(strings.TrimSpace(req.ValueType))
	normalizedValue, err := normalizeAndValidateValue(valueType, req.Value)
	if err != nil {
		return ConfigDTO{}, err
	}
	if domainErr := validateKnownConfigValue(key, valueType, normalizedValue); domainErr != nil {
		return ConfigDTO{}, domainErr
	}
	group := strings.ToLower(strings.TrimSpace(req.GroupName))
	if group == "" {
		group = "general"
	}

	id, err := uuid.NewV7()
	if err != nil {
		return ConfigDTO{}, apperr.Internal(err)
	}

	item, err := s.repo.CreateConfig(ctx, &sysconfigdb.CreateConfigParams{
		ID:          id,
		ConfigKey:   key,
		ConfigValue: normalizedValue,
		ValueType:   valueType,
		GroupName:   group,
		Description: strings.TrimSpace(req.Description),
		IsPublic:    req.IsPublic,
	})
	if err != nil {
		if isAppErrCode(err, apperr.CodeConflict) {
			return ConfigDTO{}, errConfigAlreadyExists()
		}
		return ConfigDTO{}, err
	}
	s.invalidateCache()
	return item, nil
}

// UpdateConfig validates and updates an existing dynamic parameter.
func (s *Service) UpdateConfig(ctx context.Context, id uuid.UUID, req *UpdateConfigRequest) (ConfigDTO, error) {
	existing, err := s.repo.GetConfigByID(ctx, id)
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return ConfigDTO{}, errConfigNotFound()
		}
		return ConfigDTO{}, err
	}

	if req.IsPublic && IsSensitiveKey(existing.Key) {
		return ConfigDTO{}, errConfigSensitivePublic()
	}

	valueType := strings.ToLower(strings.TrimSpace(req.ValueType))
	if existing.IsSystem && valueType != existing.ValueType {
		return ConfigDTO{}, errConfigSystemImmutable()
	}

	normalizedValue, err := normalizeAndValidateValue(valueType, req.Value)
	if err != nil {
		return ConfigDTO{}, err
	}
	if domainErr := validateKnownConfigValue(existing.Key, valueType, normalizedValue); domainErr != nil {
		return ConfigDTO{}, domainErr
	}
	group := strings.ToLower(strings.TrimSpace(req.GroupName))
	if group == "" {
		group = existing.GroupName
	}

	updated, err := s.repo.UpdateConfig(ctx, &sysconfigdb.UpdateConfigParams{
		ID:          id,
		ConfigValue: normalizedValue,
		ValueType:   valueType,
		GroupName:   group,
		Description: strings.TrimSpace(req.Description),
		IsPublic:    req.IsPublic,
	})
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			// Distinguish concurrent deletion from a concurrent is_system guard rejection.
			if current, getErr := s.repo.GetConfigByID(ctx, id); getErr == nil && current.IsSystem && current.ValueType != valueType {
				return ConfigDTO{}, errConfigSystemImmutable()
			}
			return ConfigDTO{}, errConfigNotFound()
		}
		return ConfigDTO{}, err
	}
	s.invalidateCache()
	return updated, nil
}

// DeleteConfig deletes a non-system parameter.
func (s *Service) DeleteConfig(ctx context.Context, id uuid.UUID) error {
	existing, err := s.repo.GetConfigByID(ctx, id)
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return errConfigNotFound()
		}
		return err
	}
	if existing.IsSystem {
		return errConfigSystemImmutable()
	}
	n, err := s.repo.DeleteConfig(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		// Distinguish concurrent deletion from a concurrent is_system flip.
		if current, getErr := s.repo.GetConfigByID(ctx, id); getErr == nil && current.IsSystem {
			return errConfigSystemImmutable()
		}
		return errConfigNotFound()
	}
	s.invalidateCache()
	return nil
}

// ListDictTypes returns dictionary types matching optional filters.
func (s *Service) ListDictTypes(ctx context.Context, search, status string) ([]DictTypeDTO, error) {
	return s.repo.ListDictTypes(ctx, strings.TrimSpace(search), strings.ToLower(strings.TrimSpace(status)))
}

// CreateDictType creates a new dictionary type.
// Note: dict_types.code is unique case-insensitively (lower(code)), while
// dict_items.value is unique case-sensitively per type so distinct enum tokens
// such as "Active" and "active" remain unambiguous when mapped in callers.
func (s *Service) CreateDictType(ctx context.Context, req CreateDictTypeRequest) (DictTypeDTO, error) {
	code := strings.TrimSpace(req.Code)
	if !dictCodePattern.MatchString(code) {
		return DictTypeDTO{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "code", Tag: "pattern"}})
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status == "" {
		status = StatusActive
	}

	id, err := uuid.NewV7()
	if err != nil {
		return DictTypeDTO{}, apperr.Internal(err)
	}

	created, err := s.repo.CreateDictType(ctx, &sysconfigdb.CreateDictTypeParams{
		ID:          id,
		Code:        code,
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
		Status:      status,
	})
	if err != nil {
		if isAppErrCode(err, apperr.CodeConflict) {
			return DictTypeDTO{}, errDictTypeAlreadyExists()
		}
		return DictTypeDTO{}, err
	}
	return created, nil
}

// UpdateDictType updates an existing dictionary type while protecting system-owned types.
func (s *Service) UpdateDictType(ctx context.Context, id uuid.UUID, req UpdateDictTypeRequest) (DictTypeDTO, error) {
	existing, err := s.repo.GetDictTypeByID(ctx, id)
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return DictTypeDTO{}, errDictTypeNotFound()
		}
		return DictTypeDTO{}, err
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if existing.IsSystem && status != StatusActive {
		return DictTypeDTO{}, errDictTypeSystemImmutable()
	}

	updated, err := s.repo.UpdateDictType(ctx, &sysconfigdb.UpdateDictTypeParams{
		ID:          id,
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
		Status:      status,
	})
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			// Distinguish concurrent deletion from a concurrent is_system guard rejection.
			if current, getErr := s.repo.GetDictTypeByID(ctx, id); getErr == nil && current.IsSystem && status != StatusActive {
				return DictTypeDTO{}, errDictTypeSystemImmutable()
			}
			return DictTypeDTO{}, errDictTypeNotFound()
		}
		return DictTypeDTO{}, err
	}
	return updated, nil
}

// DeleteDictType deletes a non-system dictionary type and cascades its items.
func (s *Service) DeleteDictType(ctx context.Context, id uuid.UUID) error {
	existing, err := s.repo.GetDictTypeByID(ctx, id)
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return errDictTypeNotFound()
		}
		return err
	}
	if existing.IsSystem {
		return errDictTypeSystemImmutable()
	}
	n, err := s.repo.DeleteDictType(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		// Distinguish concurrent deletion from a concurrent is_system flip.
		if current, getErr := s.repo.GetDictTypeByID(ctx, id); getErr == nil && current.IsSystem {
			return errDictTypeSystemImmutable()
		}
		return errDictTypeNotFound()
	}
	return nil
}

// ListDictItemsByType returns all items belonging to a dictionary type.
func (s *Service) ListDictItemsByType(ctx context.Context, typeID uuid.UUID) ([]DictItemDTO, error) {
	if _, err := s.repo.GetDictTypeByID(ctx, typeID); err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return nil, errDictTypeNotFound()
		}
		return nil, err
	}
	return s.repo.ListDictItemsByType(ctx, typeID)
}

// LookupActiveDictItems returns active enum options for an active dictionary type code.
func (s *Service) LookupActiveDictItems(ctx context.Context, code string) ([]DictLookupItemDTO, error) {
	dt, err := s.repo.GetDictTypeByCode(ctx, strings.TrimSpace(code))
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return nil, errDictTypeNotFound()
		}
		return nil, err
	}
	if dt.Status != StatusActive {
		return nil, errDictTypeNotFound()
	}
	items, err := s.repo.ListActiveDictItemsByTypeCode(ctx, dt.Code)
	if err != nil {
		return nil, err
	}
	out := make([]DictLookupItemDTO, 0, len(items))
	for i := range items {
		out = append(out, DictLookupItemDTO{
			Label:     items[i].Label,
			Value:     items[i].Value,
			Color:     items[i].Color,
			SortOrder: items[i].SortOrder,
			Remark:    items[i].Remark,
		})
	}
	return out, nil
}

// CreateDictItem creates a dictionary item under the specified type.
func (s *Service) CreateDictItem(ctx context.Context, typeID uuid.UUID, req *CreateDictItemRequest) (DictItemDTO, error) {
	if _, err := s.repo.GetDictTypeByID(ctx, typeID); err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return DictItemDTO{}, errDictTypeNotFound()
		}
		return DictItemDTO{}, err
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status == "" {
		status = StatusActive
	}
	id, err := uuid.NewV7()
	if err != nil {
		return DictItemDTO{}, apperr.Internal(err)
	}

	created, err := s.repo.CreateDictItem(ctx, &sysconfigdb.CreateDictItemParams{
		ID:        id,
		TypeID:    typeID,
		Label:     strings.TrimSpace(req.Label),
		Value:     strings.TrimSpace(req.Value),
		Color:     strings.TrimSpace(req.Color),
		SortOrder: req.SortOrder,
		Status:    status,
		Remark:    strings.TrimSpace(req.Remark),
	})
	if err != nil {
		if isAppErrCode(err, apperr.CodeConflict) {
			// database.MapError collapses both unique (23505) and FK (23503) violations
			// into CodeConflict; recheck the parent type to avoid misreporting deletion
			// as a duplicate item value.
			if _, getErr := s.repo.GetDictTypeByID(ctx, typeID); getErr != nil {
				if isAppErrCode(getErr, apperr.CodeNotFound) {
					return DictItemDTO{}, errDictTypeNotFound()
				}
				return DictItemDTO{}, getErr
			}
			return DictItemDTO{}, errDictItemAlreadyExists()
		}
		return DictItemDTO{}, err
	}
	return created, nil
}

// UpdateDictItem updates an existing dictionary item while protecting system-owned items.
func (s *Service) UpdateDictItem(ctx context.Context, id uuid.UUID, req *UpdateDictItemRequest) (DictItemDTO, error) {
	existing, err := s.repo.GetDictItemByID(ctx, id)
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return DictItemDTO{}, errDictItemNotFound()
		}
		return DictItemDTO{}, err
	}
	value := strings.TrimSpace(req.Value)
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if existing.IsSystem && (value != existing.Value || status != StatusActive) {
		return DictItemDTO{}, errDictItemSystemImmutable()
	}

	updated, err := s.repo.UpdateDictItem(ctx, &sysconfigdb.UpdateDictItemParams{
		ID:        id,
		Label:     strings.TrimSpace(req.Label),
		Value:     value,
		Color:     strings.TrimSpace(req.Color),
		SortOrder: req.SortOrder,
		Status:    status,
		Remark:    strings.TrimSpace(req.Remark),
	})
	if err != nil {
		if isAppErrCode(err, apperr.CodeConflict) {
			return DictItemDTO{}, errDictItemAlreadyExists()
		}
		if isAppErrCode(err, apperr.CodeNotFound) {
			// Distinguish concurrent deletion from a concurrent is_system guard rejection.
			if current, getErr := s.repo.GetDictItemByID(ctx, id); getErr == nil && current.IsSystem && (value != current.Value || status != StatusActive) {
				return DictItemDTO{}, errDictItemSystemImmutable()
			}
			return DictItemDTO{}, errDictItemNotFound()
		}
		return DictItemDTO{}, err
	}
	return updated, nil
}

// DeleteDictItem deletes a non-system dictionary item.
func (s *Service) DeleteDictItem(ctx context.Context, id uuid.UUID) error {
	existing, err := s.repo.GetDictItemByID(ctx, id)
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return errDictItemNotFound()
		}
		return err
	}
	if existing.IsSystem {
		return errDictItemSystemImmutable()
	}
	n, err := s.repo.DeleteDictItem(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		// Distinguish concurrent deletion from a concurrent is_system flip.
		if current, getErr := s.repo.GetDictItemByID(ctx, id); getErr == nil && current.IsSystem {
			return errDictItemSystemImmutable()
		}
		return errDictItemNotFound()
	}
	return nil
}

func validateKnownConfigValue(key, valueType, normalizedValue string) error {
	if strings.EqualFold(strings.TrimSpace(key), "security.password_min_length") {
		if valueType != ValueTypeNumber {
			return errConfigValueInvalid("security.password_min_length must be a number")
		}
		n, err := strconv.Atoi(normalizedValue)
		if err != nil || n < security.MinPasswordLength || n > security.MaxPasswordLength {
			return errConfigValueInvalid(fmt.Sprintf("security.password_min_length must be an integer between %d and %d", security.MinPasswordLength, security.MaxPasswordLength))
		}
	}
	return nil
}

func normalizeAndValidateValue(valueType, raw string) (string, error) {
	switch valueType {
	case ValueTypeString:
		return raw, nil
	case ValueTypeBoolean:
		v := strings.ToLower(strings.TrimSpace(raw))
		if v != "true" && v != "false" {
			return "", errConfigValueInvalid("boolean value must be 'true' or 'false'")
		}
		return v, nil
	case ValueTypeNumber:
		v := strings.TrimSpace(raw)
		if !strictNumberPattern.MatchString(v) {
			return "", errConfigValueInvalid("number value must be a valid finite decimal number")
		}
		n, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return "", errConfigValueInvalid("number value must be a valid finite number")
		}
		return v, nil
	case ValueTypeJSON:
		v := strings.TrimSpace(raw)
		if !json.Valid([]byte(v)) {
			return "", errConfigValueInvalid("json value must be valid JSON")
		}
		return v, nil
	default:
		return "", errConfigValueInvalid("unsupported value type")
	}
}
