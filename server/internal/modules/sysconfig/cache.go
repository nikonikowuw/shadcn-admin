package sysconfig

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/platform/apperr"
)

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

	rawItems, err := s.repo.ListPublicConfigs(ctx)
	if err != nil {
		return nil, "", err
	}
	items := buildPublicConfigs(rawItems)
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

// buildPublicConfigs strips the private site.logo_file_id fetched in the same query
// and derives site.logo_url so internal file references are never exposed publicly.
func buildPublicConfigs(raw []PublicConfigDTO) []PublicConfigDTO {
	items := make([]PublicConfigDTO, 0, len(raw))
	var logoID uuid.UUID
	for _, row := range raw {
		normKey := keyTrimLower(row.Key)
		if normKey == KeySiteLogoFileID {
			if parsed, parseErr := uuid.Parse(strings.TrimSpace(row.Value)); parseErr == nil && parsed != uuid.Nil {
				logoID = parsed
			}
			continue
		}
		if normKey == PublicKeySiteLogoURL {
			continue
		}
		items = append(items, row)
	}
	if logoID != uuid.Nil {
		items = append(items, PublicConfigDTO{
			Key:       PublicKeySiteLogoURL,
			Value:     SiteLogoPublicPath(logoID),
			ValueType: ValueTypeString,
		})
		slices.SortFunc(items, func(a, b PublicConfigDTO) int {
			return strings.Compare(strings.ToLower(a.Key), strings.ToLower(b.Key))
		})
	}
	return items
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

func (s *Service) lookupRawCached(ctx context.Context, key string) (value string, found bool, err error) {
	norm := keyTrimLower(key)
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
		if !apperr.HasCode(err, apperr.CodeNotFound) {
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
		return nil, true, errConfigValueInvalid(fmt.Sprintf("%s must be a valid JSON string array", keyTrimLower(key)))
	}
	return out, true, nil
}
