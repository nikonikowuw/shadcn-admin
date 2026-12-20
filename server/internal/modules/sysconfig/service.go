package sysconfig

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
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
	if isPublicPasswordPolicyKey(strings.ToLower(strings.TrimSpace(key))) {
		return false
	}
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
	items, err = s.attachDerivedPublicConfigs(ctx, items)
	if err != nil {
		return nil, "", err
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

// attachDerivedPublicConfigs derives site.logo_url from the internal site.logo_file_id
// so single-source-of-truth file references never drift from public branding URLs.
func (s *Service) attachDerivedPublicConfigs(ctx context.Context, items []PublicConfigDTO) ([]PublicConfigDTO, error) {
	logoCfg, err := s.repo.GetConfigByKey(ctx, KeySiteLogoFileID)
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return items, nil //nolint:nilerr // missing logo key means built-in default logo
		}
		return nil, err
	}
	rawID := strings.TrimSpace(logoCfg.Value)
	if rawID == "" {
		return items, nil
	}
	logoID, parseErr := uuid.Parse(rawID)
	if parseErr != nil || logoID == uuid.Nil {
		return items, nil //nolint:nilerr // malformed stored logo file ID falls back to built-in default logo
	}
	derived := PublicConfigDTO{
		Key:       PublicKeySiteLogoURL,
		Value:     SiteLogoPublicPath(logoID),
		ValueType: ValueTypeString,
	}
	replaced := false
	for i := range items {
		if strings.EqualFold(items[i].Key, PublicKeySiteLogoURL) {
			items[i] = derived
			replaced = true
			break
		}
	}
	if !replaced {
		items = append(items, derived)
		slices.SortFunc(items, func(a, b PublicConfigDTO) int {
			return strings.Compare(strings.ToLower(a.Key), strings.ToLower(b.Key))
		})
	}
	return items, nil
}

// UploadSiteLogo stores a validated branding image, atomically replaces site.logo_file_id,
// soft-deletes any genuinely superseded logo file, and invalidates the public config cache.
func (s *Service) UploadSiteLogo(ctx context.Context, actorID uuid.UUID, filename string, r io.Reader) (SiteLogoResponse, error) {
	if s.logo == nil {
		return SiteLogoResponse{}, apperr.New(http.StatusServiceUnavailable, apperr.CodeServiceUnavailable, "site logo storage is not configured")
	}

	newFileID, err := s.logo.UploadLogo(ctx, actorID, filename, r)
	if err != nil {
		return SiteLogoResponse{}, err
	}

	var prevFileID uuid.UUID
	txErr := s.withConfigLock(ctx, func(store Store) error {
		existing, getErr := store.GetConfigByKey(ctx, KeySiteLogoFileID)
		switch {
		case getErr == nil:
			if parsed, parseErr := uuid.Parse(strings.TrimSpace(existing.Value)); parseErr == nil {
				prevFileID = parsed
			}
			_, updateErr := store.UpdateConfig(ctx, &sysconfigdb.UpdateConfigParams{
				ID:          existing.ID,
				ConfigValue: newFileID.String(),
				ValueType:   ValueTypeString,
				GroupName:   existing.GroupName,
				Description: existing.Description,
				IsPublic:    false,
			})
			return updateErr
		case isAppErrCode(getErr, apperr.CodeNotFound):
			id, idErr := uuid.NewV7()
			if idErr != nil {
				return apperr.Internal(idErr)
			}
			_, createErr := store.CreateConfig(ctx, &sysconfigdb.CreateConfigParams{
				ID:          id,
				ConfigKey:   KeySiteLogoFileID,
				ConfigValue: newFileID.String(),
				ValueType:   ValueTypeString,
				GroupName:   "general",
				Description: "Managed file ID for the custom site logo",
				IsPublic:    false,
				IsSystem:    true,
			})
			return createErr
		default:
			return getErr
		}
	})
	if txErr != nil {
		s.logo.SoftDeleteLogo(context.WithoutCancel(ctx), newFileID)
		return SiteLogoResponse{}, txErr
	}
	if prevFileID != uuid.Nil && prevFileID != newFileID {
		s.logo.SoftDeleteLogo(context.WithoutCancel(ctx), prevFileID)
	}
	s.invalidateCache()
	return SiteLogoResponse{LogoURL: SiteLogoPublicPath(newFileID)}, nil
}

// DeleteSiteLogo clears site.logo_file_id so clients fall back to the built-in default logo,
// soft-deletes the previously active logo file, and invalidates the public config cache.
func (s *Service) DeleteSiteLogo(ctx context.Context) (SiteLogoResponse, error) {
	var prevFileID uuid.UUID
	txErr := s.withConfigLock(ctx, func(store Store) error {
		existing, getErr := store.GetConfigByKey(ctx, KeySiteLogoFileID)
		if getErr != nil {
			if isAppErrCode(getErr, apperr.CodeNotFound) {
				return nil
			}
			return getErr
		}
		if parsed, parseErr := uuid.Parse(strings.TrimSpace(existing.Value)); parseErr == nil {
			prevFileID = parsed
		}
		if strings.TrimSpace(existing.Value) == "" {
			return nil
		}
		_, updateErr := store.UpdateConfig(ctx, &sysconfigdb.UpdateConfigParams{
			ID:          existing.ID,
			ConfigValue: "",
			ValueType:   ValueTypeString,
			GroupName:   existing.GroupName,
			Description: existing.Description,
			IsPublic:    false,
		})
		return updateErr
	})
	if txErr != nil {
		return SiteLogoResponse{}, txErr
	}
	if prevFileID != uuid.Nil && s.logo != nil {
		s.logo.SoftDeleteLogo(context.WithoutCancel(ctx), prevFileID)
	}
	s.invalidateCache()
	return SiteLogoResponse{LogoURL: ""}, nil
}

// OpenSiteLogo opens the currently configured custom site logo stream for public delivery.
func (s *Service) OpenSiteLogo(ctx context.Context) (SiteLogoStream, error) {
	if s.logo == nil {
		return SiteLogoStream{}, errSiteLogoNotFound()
	}
	rawID, found, err := s.LookupString(ctx, KeySiteLogoFileID)
	if err != nil {
		return SiteLogoStream{}, err
	}
	if !found {
		return SiteLogoStream{}, errSiteLogoNotFound()
	}
	fileID, parseErr := uuid.Parse(strings.TrimSpace(rawID))
	if parseErr != nil || fileID == uuid.Nil {
		return SiteLogoStream{}, errSiteLogoNotFound()
	}
	stream, err := s.logo.OpenLogo(ctx, fileID)
	if err != nil {
		if isAppErrCode(err, "FILE_NOT_FOUND") || isAppErrCode(err, apperr.CodeNotFound) {
			return SiteLogoStream{}, errSiteLogoNotFound()
		}
		return SiteLogoStream{}, err
	}
	return stream, nil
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

// LookupInt64 returns a cached 64-bit integer parameter value, distinguishing missing/invalid keys from DB errors.
func (s *Service) LookupInt64(ctx context.Context, key string) (value int64, found bool, err error) {
	val, ok, err := s.lookupRawCached(ctx, key)
	if err != nil || !ok {
		return 0, false, err
	}
	n, parseErr := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
	if parseErr != nil {
		return 0, false, nil //nolint:nilerr // parse failure intentionally maps to found=false
	}
	return n, true, nil
}

// LookupStringSlice returns a cached JSON string array parameter value.
// Missing keys return (nil, false, nil); malformed JSON returns an error so
// security-critical allowlists fail closed instead of opening to all inputs.
func (s *Service) LookupStringSlice(ctx context.Context, key string) (values []string, found bool, err error) {
	val, ok, err := s.lookupRawCached(ctx, key)
	if err != nil || !ok {
		return nil, false, err
	}
	var out []string
	if unmarshalErr := json.Unmarshal([]byte(strings.TrimSpace(val)), &out); unmarshalErr != nil {
		return nil, true, errConfigValueInvalid(fmt.Sprintf("%s must be a valid JSON string array", strings.ToLower(strings.TrimSpace(key))))
	}
	return out, true, nil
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

// CreateConfig validates and creates a new dynamic parameter.
func (s *Service) CreateConfig(ctx context.Context, req *CreateConfigRequest) (ConfigDTO, error) {
	key := strings.TrimSpace(req.Key)
	if !configKeyPattern.MatchString(key) {
		return ConfigDTO{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "key", Tag: "pattern"}})
	}
	if isManagedLogoKey(strings.ToLower(key)) {
		return ConfigDTO{}, errConfigSystemImmutable()
	}
	if req.IsPublic && isPublicExposureForbidden(key) {
		return ConfigDTO{}, errConfigSensitivePublic()
	}
	valueType := strings.ToLower(strings.TrimSpace(req.ValueType))
	normalizedValue, err := normalizeAndValidateValue(valueType, req.Value)
	if err != nil {
		return ConfigDTO{}, err
	}
	normalizedValue, domainErr := validateKnownConfigValue(key, valueType, normalizedValue)
	if domainErr != nil {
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

	var item ConfigDTO
	if txErr := s.withConfigLock(ctx, func(store Store) error {
		if crossErr := validateConfigCrossFields(ctx, store, key, normalizedValue); crossErr != nil {
			return crossErr
		}
		created, createErr := store.CreateConfig(ctx, &sysconfigdb.CreateConfigParams{
			ID:          id,
			ConfigKey:   key,
			ConfigValue: normalizedValue,
			ValueType:   valueType,
			GroupName:   group,
			Description: strings.TrimSpace(req.Description),
			IsPublic:    req.IsPublic,
		})
		if createErr != nil {
			if isAppErrCode(createErr, apperr.CodeConflict) {
				return errConfigAlreadyExists()
			}
			return createErr
		}
		item = created
		return nil
	}); txErr != nil {
		return ConfigDTO{}, txErr
	}
	s.invalidateCache()
	return item, nil
}

// UpdateConfig validates and updates an existing dynamic parameter.
func (s *Service) UpdateConfig(ctx context.Context, id uuid.UUID, req *UpdateConfigRequest) (ConfigDTO, error) {
	var updated ConfigDTO
	if txErr := s.withConfigLock(ctx, func(store Store) error {
		existing, err := store.GetConfigByID(ctx, id)
		if err != nil {
			if isAppErrCode(err, apperr.CodeNotFound) {
				return errConfigNotFound()
			}
			return err
		}

		if isManagedLogoKey(strings.ToLower(strings.TrimSpace(existing.Key))) {
			return errConfigSystemImmutable()
		}
		if req.IsPublic && isPublicExposureForbidden(existing.Key) {
			return errConfigSensitivePublic()
		}

		valueType := strings.ToLower(strings.TrimSpace(req.ValueType))
		if existing.IsSystem && valueType != existing.ValueType {
			return errConfigSystemImmutable()
		}

		normalizedValue, err := normalizeAndValidateValue(valueType, req.Value)
		if err != nil {
			return err
		}
		normalizedValue, domainErr := validateKnownConfigValue(existing.Key, valueType, normalizedValue)
		if domainErr != nil {
			return domainErr
		}
		if crossErr := validateConfigCrossFields(ctx, store, existing.Key, normalizedValue); crossErr != nil {
			return crossErr
		}
		group := strings.ToLower(strings.TrimSpace(req.GroupName))
		if group == "" {
			group = existing.GroupName
		}

		row, err := store.UpdateConfig(ctx, &sysconfigdb.UpdateConfigParams{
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
				if current, getErr := store.GetConfigByID(ctx, id); getErr == nil && current.IsSystem && current.ValueType != valueType {
					return errConfigSystemImmutable()
				}
				return errConfigNotFound()
			}
			return err
		}
		updated = row
		return nil
	}); txErr != nil {
		return ConfigDTO{}, txErr
	}
	s.invalidateCache()
	return updated, nil
}

// BatchUpsertConfigs atomically updates existing parameters (or initializes known policy keys)
// and validates paired cross-field constraints against the post-write state before committing.
func (s *Service) BatchUpsertConfigs(ctx context.Context, req *BatchUpsertConfigsRequest) ([]ConfigDTO, error) {
	if req == nil || len(req.Items) == 0 {
		return nil, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "items", Tag: "required"}})
	}

	type preparedItem struct {
		key             string
		normKey         string
		valueType       string
		normalizedValue string
		groupName       string
		description     string
		isPublic        *bool
	}
	prepared := make([]preparedItem, 0, len(req.Items))
	seenKeys := make(map[string]struct{}, len(req.Items))
	for _, raw := range req.Items {
		key := strings.TrimSpace(raw.Key)
		if !configKeyPattern.MatchString(key) {
			return nil, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "key", Tag: "pattern"}})
		}
		normKey := strings.ToLower(key)
		if isManagedLogoKey(normKey) {
			return nil, errConfigSystemImmutable()
		}
		if _, dup := seenKeys[normKey]; dup {
			return nil, errConfigValueInvalid(fmt.Sprintf("duplicate config key in batch: %s", key))
		}
		seenKeys[normKey] = struct{}{}

		if raw.IsPublic != nil && *raw.IsPublic && isPublicExposureForbidden(key) {
			return nil, errConfigSensitivePublic()
		}
		valueType := strings.ToLower(strings.TrimSpace(raw.ValueType))
		normalizedValue, err := normalizeAndValidateValue(valueType, raw.Value)
		if err != nil {
			return nil, err
		}
		normalizedValue, domainErr := validateKnownConfigValue(key, valueType, normalizedValue)
		if domainErr != nil {
			return nil, domainErr
		}
		prepared = append(prepared, preparedItem{
			key:             key,
			normKey:         normKey,
			valueType:       valueType,
			normalizedValue: normalizedValue,
			groupName:       strings.ToLower(strings.TrimSpace(raw.GroupName)),
			description:     strings.TrimSpace(raw.Description),
			isPublic:        raw.IsPublic,
		})
	}

	var results []ConfigDTO
	if txErr := s.withConfigLock(ctx, func(store Store) error {
		results = make([]ConfigDTO, 0, len(prepared))
		for _, item := range prepared {
			existing, getErr := store.GetConfigByKey(ctx, item.key)
			switch {
			case getErr == nil:
				if existing.IsSystem && item.valueType != existing.ValueType {
					return errConfigSystemImmutable()
				}
				group := item.groupName
				if group == "" {
					group = existing.GroupName
				}
				desc := item.description
				if desc == "" {
					desc = existing.Description
				}
				isPublic := existing.IsPublic
				if item.isPublic != nil {
					isPublic = *item.isPublic
				}
				updated, updateErr := store.UpdateConfig(ctx, &sysconfigdb.UpdateConfigParams{
					ID:          existing.ID,
					ConfigValue: item.normalizedValue,
					ValueType:   item.valueType,
					GroupName:   group,
					Description: desc,
					IsPublic:    isPublic,
				})
				if updateErr != nil {
					return updateErr
				}
				results = append(results, updated)
			case isAppErrCode(getErr, apperr.CodeNotFound):
				if !isKnownPolicyKey(item.normKey) {
					return errConfigNotFound()
				}
				id, idErr := uuid.NewV7()
				if idErr != nil {
					return apperr.Internal(idErr)
				}
				group := item.groupName
				if group == "" {
					group = "general"
				}
				isPublic := false
				if item.isPublic != nil {
					isPublic = *item.isPublic
				}
				created, createErr := store.CreateConfig(ctx, &sysconfigdb.CreateConfigParams{
					ID:          id,
					ConfigKey:   item.key,
					ConfigValue: item.normalizedValue,
					ValueType:   item.valueType,
					GroupName:   group,
					Description: item.description,
					IsPublic:    isPublic,
					IsSystem:    true,
				})
				if createErr != nil {
					if isAppErrCode(createErr, apperr.CodeConflict) {
						return errConfigAlreadyExists()
					}
					return createErr
				}
				results = append(results, created)
			default:
				return getErr
			}
		}

		// Check paired cross-field invariants against the post-write state so paired updates
		// succeed regardless of item order while any invalid pair rolls back the transaction.
		for _, item := range prepared {
			if crossErr := validateConfigCrossFields(ctx, store, item.normKey, item.normalizedValue); crossErr != nil {
				return crossErr
			}
		}
		return nil
	}); txErr != nil {
		return nil, txErr
	}

	s.invalidateCache()
	return results, nil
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

type intRangeRule struct {
	min int64
	max int64
}

var knownIntRangeRules = map[string]intRangeRule{
	"security.password_min_length":     {min: security.MinPasswordLength, max: security.MaxPasswordLength},
	"security.login_max_attempts":      {min: 3, max: 20},
	"security.login_lock_base_seconds": {min: 10, max: 600},
	"security.login_lock_max_seconds":  {min: 10, max: 86400},
	"auth.refresh_token_ttl_hours":     {min: 1, max: 720},
	"storage.max_upload_bytes":         {min: 1024, max: 1 << 30},
	"storage.max_avatar_bytes":         {min: 1024, max: 1 << 30},
	"storage.default_export_ttl_hours": {min: 1, max: 720},
	"task.artifact_ttl_hours":          {min: 1, max: 720},
	"retention.audit_log_days":         {min: 30, max: 3650},
	"retention.notification_days":      {min: 7, max: 365},
}

var knownBoolKeys = map[string]struct{}{
	"feature.registration_enabled":        {},
	"feature.oauth_enabled":               {},
	"security.password_require_uppercase": {},
	"security.password_require_lowercase": {},
	"security.password_require_digit":     {},
	"security.password_require_symbol":    {},
}

func validateKnownConfigValue(key, valueType, normalizedValue string) (string, error) {
	normKey := strings.ToLower(strings.TrimSpace(key))
	if rule, ok := knownIntRangeRules[normKey]; ok {
		if valueType != ValueTypeNumber {
			return "", errConfigValueInvalid(fmt.Sprintf("%s must be a number", normKey))
		}
		n, err := strconv.ParseInt(normalizedValue, 10, 64)
		if err != nil || n < rule.min || n > rule.max {
			return "", errConfigValueInvalid(fmt.Sprintf("%s must be an integer between %d and %d", normKey, rule.min, rule.max))
		}
		return strconv.FormatInt(n, 10), nil
	}
	if _, ok := knownBoolKeys[normKey]; ok {
		if valueType != ValueTypeBoolean {
			return "", errConfigValueInvalid(fmt.Sprintf("%s must be a boolean", normKey))
		}
		return normalizedValue, nil
	}
	if normKey == "security.allowed_email_domains" {
		if valueType != ValueTypeJSON {
			return "", errConfigValueInvalid("security.allowed_email_domains must be a JSON array")
		}
		domains, err := security.ParseEmailDomainsJSON(normalizedValue)
		if err != nil {
			return "", errConfigValueInvalid(err.Error())
		}
		encoded, marshalErr := json.Marshal(domains)
		if marshalErr != nil {
			return "", apperr.Internal(marshalErr)
		}
		return string(encoded), nil
	}
	return normalizedValue, nil
}

var publicPasswordPolicyKeys = map[string]struct{}{
	"security.password_min_length":        {},
	"security.password_require_uppercase": {},
	"security.password_require_lowercase": {},
	"security.password_require_digit":     {},
	"security.password_require_symbol":    {},
}

func isPublicPasswordPolicyKey(normKey string) bool {
	_, ok := publicPasswordPolicyKeys[normKey]
	return ok
}

// publicFeatureKeys are bootstrap feature switches consumed by anonymous clients through
// /configs/public (the sign-in page hides sign-up/OAuth entry points based on them).
// They carry no credentials, so public exposure is required even though they remain booleans
// validated by knownBoolKeys.
var publicFeatureKeys = map[string]struct{}{
	"feature.registration_enabled": {},
	"feature.oauth_enabled":        {},
}

func isPublicFeatureKey(normKey string) bool {
	_, ok := publicFeatureKeys[normKey]
	return ok
}

func isManagedLogoKey(normKey string) bool {
	return normKey == KeySiteLogoFileID || normKey == PublicKeySiteLogoURL
}

func isPublicExposureForbidden(key string) bool {
	normKey := strings.ToLower(strings.TrimSpace(key))
	if normKey == KeySiteLogoFileID {
		return true
	}
	if isPublicPasswordPolicyKey(normKey) || isPublicFeatureKey(normKey) {
		return false
	}
	if isKnownPolicyKey(normKey) {
		return true
	}
	return IsSensitiveKey(key)
}

func isKnownPolicyKey(normKey string) bool {
	if _, ok := knownIntRangeRules[normKey]; ok {
		return true
	}
	if _, ok := knownBoolKeys[normKey]; ok {
		return true
	}
	return normKey == "security.allowed_email_domains"
}

// validateConfigCrossFields enforces relational invariants across paired runtime policy parameters.
func validateConfigCrossFields(ctx context.Context, store Store, key, normalizedValue string) error {
	normKey := strings.ToLower(strings.TrimSpace(key))
	val, err := strconv.ParseInt(normalizedValue, 10, 64)
	if err != nil {
		// Non-integer keys have no cross-field numeric constraints to verify.
		return nil //nolint:nilerr // intentional skip for non-integer config values
	}

	readPeerInt64 := func(peerKey string) (int64, bool, error) {
		item, getErr := store.GetConfigByKey(ctx, peerKey)
		if getErr != nil {
			if isAppErrCode(getErr, apperr.CodeNotFound) {
				return 0, false, nil
			}
			return 0, false, getErr
		}
		n, parseErr := strconv.ParseInt(strings.TrimSpace(item.Value), 10, 64)
		if parseErr != nil {
			return 0, false, nil //nolint:nilerr // corrupted peer is handled by runtime fallback
		}
		return n, true, nil
	}

	switch normKey {
	case "storage.max_avatar_bytes":
		if maxUpload, ok, peerErr := readPeerInt64("storage.max_upload_bytes"); peerErr != nil {
			return peerErr
		} else if ok && val > maxUpload {
			return errConfigValueInvalid(fmt.Sprintf("storage.max_avatar_bytes (%d) must not exceed storage.max_upload_bytes (%d)", val, maxUpload))
		}
	case "storage.max_upload_bytes":
		if maxAvatar, ok, peerErr := readPeerInt64("storage.max_avatar_bytes"); peerErr != nil {
			return peerErr
		} else if ok && val < maxAvatar {
			return errConfigValueInvalid(fmt.Sprintf("storage.max_upload_bytes (%d) must be greater than or equal to storage.max_avatar_bytes (%d)", val, maxAvatar))
		}
	case "security.login_lock_base_seconds":
		if maxDelay, ok, peerErr := readPeerInt64("security.login_lock_max_seconds"); peerErr != nil {
			return peerErr
		} else if ok && val > maxDelay {
			return errConfigValueInvalid(fmt.Sprintf("security.login_lock_base_seconds (%d) must not exceed security.login_lock_max_seconds (%d)", val, maxDelay))
		}
	case "security.login_lock_max_seconds":
		if baseDelay, ok, peerErr := readPeerInt64("security.login_lock_base_seconds"); peerErr != nil {
			return peerErr
		} else if ok && val < baseDelay {
			return errConfigValueInvalid(fmt.Sprintf("security.login_lock_max_seconds (%d) must be greater than or equal to security.login_lock_base_seconds (%d)", val, baseDelay))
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
