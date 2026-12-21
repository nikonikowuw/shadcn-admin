package sysconfig

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/sysconfig/internal/sysconfigdb"
	"tianshu/server/internal/platform/apperr"
)

type memoryStore struct {
	mu         sync.Mutex
	configs    map[uuid.UUID]ConfigDTO
	types      map[uuid.UUID]DictTypeDTO
	items      map[uuid.UUID]DictItemDTO
	pubQueries int
	keyQueries int
}

func newMemoryStore() *memoryStore {
	return &memoryStore{
		configs: make(map[uuid.UUID]ConfigDTO),
		types:   make(map[uuid.UUID]DictTypeDTO),
		items:   make(map[uuid.UUID]DictItemDTO),
	}
}

func (m *memoryStore) ListConfigs(_ context.Context, _, _ string) ([]ConfigDTO, error) {
	out := make([]ConfigDTO, 0, len(m.configs))
	for _, c := range m.configs {
		out = append(out, c)
	}
	return out, nil
}

func (m *memoryStore) ListConfigGroups(_ context.Context) ([]string, error) {
	seen := make(map[string]struct{})
	for _, c := range m.configs {
		seen[c.GroupName] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for g := range seen {
		out = append(out, g)
	}
	sort.Strings(out)
	return out, nil
}

func (m *memoryStore) ListPublicConfigs(_ context.Context) ([]PublicConfigDTO, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pubQueries++
	out := make([]PublicConfigDTO, 0)
	for _, c := range m.configs {
		if c.IsPublic || strings.EqualFold(c.Key, KeySiteLogoFileID) {
			out = append(out, PublicConfigDTO{Key: c.Key, Value: c.Value, ValueType: c.ValueType})
		}
	}
	return out, nil
}

func (m *memoryStore) GetConfigByID(_ context.Context, id uuid.UUID) (ConfigDTO, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.configs[id]
	if !ok {
		return ConfigDTO{}, apperr.NotFound(apperr.CodeNotFound, "not found")
	}
	return c, nil
}

func (m *memoryStore) GetConfigByKey(_ context.Context, key string) (ConfigDTO, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.keyQueries++
	for _, c := range m.configs {
		if strings.EqualFold(c.Key, key) {
			return c, nil
		}
	}
	return ConfigDTO{}, apperr.NotFound(apperr.CodeNotFound, "not found")
}

func (m *memoryStore) CreateConfig(_ context.Context, arg *sysconfigdb.CreateConfigParams) (ConfigDTO, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.configs {
		if strings.EqualFold(c.Key, arg.ConfigKey) {
			return ConfigDTO{}, apperr.Conflict(apperr.CodeConflict, "conflict")
		}
	}
	dto := ConfigDTO{
		ID:          arg.ID,
		Key:         arg.ConfigKey,
		Value:       arg.ConfigValue,
		ValueType:   arg.ValueType,
		GroupName:   arg.GroupName,
		Description: arg.Description,
		IsPublic:    arg.IsPublic,
		IsSystem:    arg.IsSystem,
	}
	m.configs[dto.ID] = dto
	return dto, nil
}

func (m *memoryStore) UpdateConfig(_ context.Context, arg *sysconfigdb.UpdateConfigParams) (ConfigDTO, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.configs[arg.ID]
	if !ok {
		return ConfigDTO{}, apperr.NotFound(apperr.CodeNotFound, "not found")
	}
	c.Value = arg.ConfigValue
	c.ValueType = arg.ValueType
	c.GroupName = arg.GroupName
	c.Description = arg.Description
	c.IsPublic = arg.IsPublic
	m.configs[arg.ID] = c
	return c, nil
}

func (m *memoryStore) DeleteConfig(_ context.Context, id uuid.UUID) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.configs[id]; !ok {
		return 0, nil
	}
	delete(m.configs, id)
	return 1, nil
}

func (m *memoryStore) ListDictTypes(_ context.Context, _, _ string) ([]DictTypeDTO, error) {
	out := make([]DictTypeDTO, 0, len(m.types))
	for _, dt := range m.types {
		out = append(out, dt)
	}
	return out, nil
}

func (m *memoryStore) GetDictTypeByID(_ context.Context, id uuid.UUID) (DictTypeDTO, error) {
	dt, ok := m.types[id]
	if !ok {
		return DictTypeDTO{}, apperr.NotFound(apperr.CodeNotFound, "not found")
	}
	return dt, nil
}

func (m *memoryStore) GetDictTypeByCode(_ context.Context, code string) (DictTypeDTO, error) {
	for _, dt := range m.types {
		if strings.EqualFold(dt.Code, code) {
			return dt, nil
		}
	}
	return DictTypeDTO{}, apperr.NotFound(apperr.CodeNotFound, "not found")
}

func (m *memoryStore) CreateDictType(_ context.Context, arg *sysconfigdb.CreateDictTypeParams) (DictTypeDTO, error) {
	for _, dt := range m.types {
		if strings.EqualFold(dt.Code, arg.Code) {
			return DictTypeDTO{}, apperr.Conflict(apperr.CodeConflict, "conflict")
		}
	}
	dto := DictTypeDTO{
		ID:          arg.ID,
		Code:        arg.Code,
		Name:        arg.Name,
		Description: arg.Description,
		Status:      arg.Status,
	}
	m.types[dto.ID] = dto
	return dto, nil
}

func (m *memoryStore) UpdateDictType(_ context.Context, arg *sysconfigdb.UpdateDictTypeParams) (DictTypeDTO, error) {
	dt, ok := m.types[arg.ID]
	if !ok {
		return DictTypeDTO{}, apperr.NotFound(apperr.CodeNotFound, "not found")
	}
	if dt.IsSystem && arg.Status != StatusActive {
		return DictTypeDTO{}, apperr.NotFound(apperr.CodeNotFound, "not found")
	}
	dt.Name = arg.Name
	dt.Description = arg.Description
	dt.Status = arg.Status
	var count int64
	for _, item := range m.items {
		if item.TypeID == dt.ID {
			count++
		}
	}
	dt.ItemCount = count
	m.types[arg.ID] = dt
	return dt, nil
}

func (m *memoryStore) DeleteDictType(_ context.Context, id uuid.UUID) (int64, error) {
	dt, ok := m.types[id]
	if !ok || dt.IsSystem {
		return 0, nil
	}
	delete(m.types, id)
	return 1, nil
}

func (m *memoryStore) ListDictItemsByType(_ context.Context, typeID uuid.UUID) ([]DictItemDTO, error) {
	out := make([]DictItemDTO, 0)
	for _, item := range m.items {
		if item.TypeID == typeID {
			out = append(out, item)
		}
	}
	return out, nil
}

func (m *memoryStore) GetDictItemByID(_ context.Context, id uuid.UUID) (DictItemDTO, error) {
	item, ok := m.items[id]
	if !ok {
		return DictItemDTO{}, apperr.NotFound(apperr.CodeNotFound, "not found")
	}
	return item, nil
}

func (m *memoryStore) CreateDictItem(_ context.Context, arg *sysconfigdb.CreateDictItemParams) (DictItemDTO, error) {
	for _, item := range m.items {
		if item.TypeID == arg.TypeID && item.Value == arg.Value {
			return DictItemDTO{}, apperr.Conflict(apperr.CodeConflict, "conflict")
		}
	}
	dto := DictItemDTO{
		ID:        arg.ID,
		TypeID:    arg.TypeID,
		Label:     arg.Label,
		Value:     arg.Value,
		Color:     arg.Color,
		SortOrder: arg.SortOrder,
		Status:    arg.Status,
		Remark:    arg.Remark,
	}
	m.items[dto.ID] = dto
	return dto, nil
}

func (m *memoryStore) UpdateDictItem(_ context.Context, arg *sysconfigdb.UpdateDictItemParams) (DictItemDTO, error) {
	item, ok := m.items[arg.ID]
	if !ok {
		return DictItemDTO{}, apperr.NotFound(apperr.CodeNotFound, "not found")
	}
	if item.IsSystem && (arg.Value != item.Value || arg.Status != StatusActive) {
		return DictItemDTO{}, apperr.NotFound(apperr.CodeNotFound, "not found")
	}
	for id, other := range m.items {
		if id != arg.ID && other.TypeID == item.TypeID && other.Value == arg.Value {
			return DictItemDTO{}, apperr.Conflict(apperr.CodeConflict, "conflict")
		}
	}
	item.Label = arg.Label
	item.Value = arg.Value
	item.Color = arg.Color
	item.SortOrder = arg.SortOrder
	item.Status = arg.Status
	item.Remark = arg.Remark
	m.items[arg.ID] = item
	return item, nil
}

func (m *memoryStore) DeleteDictItem(_ context.Context, id uuid.UUID) (int64, error) {
	item, ok := m.items[id]
	if !ok || item.IsSystem {
		return 0, nil
	}
	delete(m.items, id)
	return 1, nil
}

func TestConfigValidationAndSystemGuards(t *testing.T) {
	store := newMemoryStore()
	svc := NewService(store)
	ctx := context.Background()

	// Invalid key format rejected.
	if _, err := svc.CreateConfig(ctx, &CreateConfigRequest{Key: "bad key!", ValueType: ValueTypeString}); !apperr.HasCode(err, apperr.CodeValidationFailed) {
		t.Fatalf("expected validation error for bad key, got %v", err)
	}

	// Typed value validation.
	if _, err := svc.CreateConfig(ctx, &CreateConfigRequest{Key: "flag.a", Value: "yes", ValueType: ValueTypeBoolean}); !apperr.HasCode(err, CodeConfigValueInvalid) {
		t.Fatalf("expected invalid boolean error, got %v", err)
	}
	if _, err := svc.CreateConfig(ctx, &CreateConfigRequest{Key: "num.a", Value: "NaN", ValueType: ValueTypeNumber}); !apperr.HasCode(err, CodeConfigValueInvalid) {
		t.Fatalf("expected invalid number error, got %v", err)
	}
	if _, err := svc.CreateConfig(ctx, &CreateConfigRequest{Key: "json.a", Value: "{bad", ValueType: ValueTypeJSON}); !apperr.HasCode(err, CodeConfigValueInvalid) {
		t.Fatalf("expected invalid json error, got %v", err)
	}

	// Valid boolean is normalized to lowercase.
	boolCfg, err := svc.CreateConfig(ctx, &CreateConfigRequest{Key: "feature.demo", Value: "TRUE", ValueType: ValueTypeBoolean, IsPublic: true})
	if err != nil {
		t.Fatalf("CreateConfig boolean: %v", err)
	}
	if boolCfg.Value != "true" || boolCfg.GroupName != "general" {
		t.Fatalf("unexpected normalized config: %+v", boolCfg)
	}

	// Duplicate key conflict (case-insensitive).
	if _, dupErr := svc.CreateConfig(ctx, &CreateConfigRequest{Key: "FEATURE.DEMO", Value: "false", ValueType: ValueTypeBoolean}); !apperr.HasCode(dupErr, CodeConfigAlreadyExists) {
		t.Fatalf("expected conflict error, got %v", dupErr)
	}

	boolTrue := true
	boolFalse := false
	strPtr := func(s string) *string { return &s }

	// System config allows value updates, blocks type change and deletion.
	sysID := uuid.Must(uuid.NewV7())
	store.configs[sysID] = ConfigDTO{ID: sysID, Key: "site.name", Value: "Tianshu", ValueType: ValueTypeString, GroupName: "general", Description: "Workspace name", IsPublic: true, IsSystem: true}
	if _, immErr := svc.UpdateConfig(ctx, sysID, &UpdateConfigRequest{Value: "123", ValueType: ValueTypeNumber}); !apperr.HasCode(immErr, CodeConfigSystemImmutable) {
		t.Fatalf("expected system immutable on type change, got %v", immErr)
	}
	if delErr := svc.DeleteConfig(ctx, sysID); !apperr.HasCode(delErr, CodeConfigSystemImmutable) {
		t.Fatalf("expected system immutable on delete, got %v", delErr)
	}
	// Partial PATCH omitting Description and IsPublic must preserve existing values.
	partial, err := svc.UpdateConfig(ctx, sysID, &UpdateConfigRequest{Value: "Acme Console", ValueType: ValueTypeString})
	if err != nil || partial.Value != "Acme Console" || !partial.IsPublic || partial.Description != "Workspace name" {
		t.Fatalf("expected partial PATCH to preserve is_public and description, got %+v err=%v", partial, err)
	}
	// Explicit empty Description clears it; explicit IsPublic=false updates it.
	cleared, err := svc.UpdateConfig(ctx, sysID, &UpdateConfigRequest{Value: "Acme Console", ValueType: ValueTypeString, Description: strPtr(""), IsPublic: &boolFalse})
	if err != nil || cleared.Description != "" || cleared.IsPublic {
		t.Fatalf("expected explicit description clear and is_public=false, got %+v err=%v", cleared, err)
	}
	updated, err := svc.UpdateConfig(ctx, sysID, &UpdateConfigRequest{Value: "Acme Console", ValueType: ValueTypeString, IsPublic: &boolTrue})
	if err != nil || updated.Value != "Acme Console" || !updated.IsPublic {
		t.Fatalf("expected system config value update to succeed, got %+v err=%v", updated, err)
	}

	// Strict number validation rejects Go-only ParseFloat extensions.
	for _, bad := range []string{"NaN", "Inf", "1_000", "0x1p2", "+1"} {
		if _, numErr := svc.CreateConfig(ctx, &CreateConfigRequest{Key: "num.bad", Value: bad, ValueType: ValueTypeNumber}); !apperr.HasCode(numErr, CodeConfigValueInvalid) {
			t.Fatalf("expected invalid number error for %q, got %v", bad, numErr)
		}
	}
	numCfg, err := svc.CreateConfig(ctx, &CreateConfigRequest{Key: "num.good", Value: "-3.14e2", ValueType: ValueTypeNumber, GroupName: "  Security  "})
	if err != nil {
		t.Fatalf("CreateConfig number: %v", err)
	}
	if numCfg.GroupName != "security" {
		t.Fatalf("expected lowercase group 'security', got %q", numCfg.GroupName)
	}

	// Sensitive keys (including camelCase, plurals, and connection strings) cannot be exposed publicly.
	for _, key := range []string{
		"smtp.password",
		"smtpPassword",
		"user.passwords",
		"auth.jwt_secret",
		"jwtSecret",
		"openai.api_key",
		"openaiApiKey",
		"openai.api_keys",
		"HTTPAuthKey",
		"webhook.token",
		"accessToken",
		"db.dsn",
		"database.url",
		"redis.url",
		"db.connection_string",
		"provider.secretkey",
		"provider.secret_keys",
		"cloud.accesskey",
		"cloud.access_keys",
		"git.sshkey",
		"git.ssh_keys",
		"auth.client_secrets",
	} {
		if !IsSensitiveKey(key) {
			t.Fatalf("expected %q to be classified sensitive", key)
		}
		if _, sensErr := svc.CreateConfig(ctx, &CreateConfigRequest{Key: key, Value: "x", ValueType: ValueTypeString, IsPublic: true}); !apperr.HasCode(sensErr, CodeConfigSensitivePublic) {
			t.Fatalf("expected sensitive public rejection for %q, got %v", key, sensErr)
		}
	}
	for _, safeKey := range []string{"security.password_min_length", "security.passwordMinLength", "site.name", "feature.registration_enabled"} {
		if IsSensitiveKey(safeKey) {
			t.Fatalf("%q must not be classified sensitive", safeKey)
		}
	}

	// Public feature switches must stay exposable: the anonymous sign-in page reads them
	// from /configs/public to hide sign-up/OAuth entry points, so toggling them cannot be
	// rejected as a sensitive-key leak.
	for _, featureKey := range []string{"feature.registration_enabled", "feature.oauth_enabled"} {
		featCfg, featErr := svc.CreateConfig(ctx, &CreateConfigRequest{Key: featureKey, Value: "true", ValueType: ValueTypeBoolean, GroupName: "feature", IsPublic: true})
		if featErr != nil {
			t.Fatalf("expected public feature switch %q to be creatable, got %v", featureKey, featErr)
		}
		if !featCfg.IsPublic {
			t.Fatalf("expected feature switch %q to keep is_public=true", featureKey)
		}
		toggled, toggleErr := svc.UpdateConfig(ctx, featCfg.ID, &UpdateConfigRequest{Value: "false", ValueType: ValueTypeBoolean, Description: strPtr("toggle"), IsPublic: &boolTrue})
		if toggleErr != nil || toggled.Value != "false" || !toggled.IsPublic {
			t.Fatalf("expected public feature switch %q toggle to succeed, got %+v err=%v", featureKey, toggled, toggleErr)
		}
	}

	// Known key domain validation enforces integer [8, 72] for security.password_min_length.
	for _, badLen := range []string{"12.5", "7", "73", "-3"} {
		if _, domErr := svc.CreateConfig(ctx, &CreateConfigRequest{Key: "security.password_min_length", Value: badLen, ValueType: ValueTypeNumber}); !apperr.HasCode(domErr, CodeConfigValueInvalid) {
			t.Fatalf("expected domain validation error for password_min_length=%q, got %v", badLen, domErr)
		}
	}
	createdMinLen, domErr := svc.CreateConfig(ctx, &CreateConfigRequest{Key: "security.password_min_length", Value: "12", ValueType: ValueTypeNumber})
	if domErr != nil {
		t.Fatalf("expected valid password_min_length=12 to succeed, got %v", domErr)
	}
	if !createdMinLen.IsSystem {
		t.Fatal("expected known policy key created via CreateConfig to be marked is_system=true")
	}

	// Typed Lookup helpers cache results and invalidate on update.
	minLen, found, lookupErr := svc.LookupInt(ctx, "security.password_min_length")
	if lookupErr != nil || !found || minLen != 12 {
		t.Fatalf("LookupInt: val=%d found=%v err=%v", minLen, found, lookupErr)
	}
	keyQueriesAfterFirst := store.keyQueries
	if minLen2, found2, lookupErr2 := svc.LookupInt(ctx, "SECURITY.PASSWORD_MIN_LENGTH"); lookupErr2 != nil || !found2 || minLen2 != 12 || store.keyQueries != keyQueriesAfterFirst {
		t.Fatalf("expected cached LookupInt hit: queries=%d->%d val=%d found=%v err=%v", keyQueriesAfterFirst, store.keyQueries, minLen2, found2, lookupErr2)
	}

	// Public config cache serves repeated reads and invalidates on write.
	pubBefore, etagBefore, err := svc.ListPublicConfigsCached(ctx)
	if err != nil || len(pubBefore) == 0 || etagBefore == "" {
		t.Fatalf("ListPublicConfigsCached initial: len=%d etag=%q err=%v", len(pubBefore), etagBefore, err)
	}
	queriesAfterFirst := store.pubQueries
	if _, etagSecond, cacheErr := svc.ListPublicConfigsCached(ctx); cacheErr != nil || etagSecond != etagBefore || store.pubQueries != queriesAfterFirst {
		t.Fatalf("expected cached hit without extra DB query: queries=%d->%d etag=%q err=%v", queriesAfterFirst, store.pubQueries, etagSecond, cacheErr)
	}
	if _, updErr := svc.UpdateConfig(ctx, sysID, &UpdateConfigRequest{Value: "Renamed Console", ValueType: ValueTypeString, IsPublic: &boolTrue}); updErr != nil {
		t.Fatalf("UpdateConfig invalidate cache: %v", updErr)
	}
	_, etagAfter, err := svc.ListPublicConfigsCached(ctx)
	if err != nil || etagAfter == etagBefore || store.pubQueries != queriesAfterFirst+1 {
		t.Fatalf("expected cache invalidation and new ETag after update: queries=%d->%d etagBefore=%q etagAfter=%q err=%v", queriesAfterFirst, store.pubQueries, etagBefore, etagAfter, err)
	}

	// DeleteConfig detects concurrent is_system flip on atomic SQL guard rejection.
	cfgFlipStore := &configSystemFlipRaceStore{memoryStore: newMemoryStore()}
	cfgFlipID := uuid.Must(uuid.NewV7())
	cfgFlipStore.configs[cfgFlipID] = ConfigDTO{ID: cfgFlipID, Key: "custom.flip", Value: "v", ValueType: ValueTypeString, GroupName: "general"}
	cfgFlipSvc := NewService(cfgFlipStore)
	if flipErr := cfgFlipSvc.DeleteConfig(ctx, cfgFlipID); !apperr.HasCode(flipErr, CodeConfigSystemImmutable) {
		t.Fatalf("expected concurrent is_system reject on DeleteConfig, got %v", flipErr)
	}

	// Weak ETag comparison per RFC 9110.
	if !etagMatches(`W/`+etagAfter, etagAfter) || !etagMatches(`"other", W/`+etagAfter, etagAfter) || etagMatches(`"mismatch"`, etagAfter) {
		t.Fatalf("unexpected etagMatches behavior for %q", etagAfter)
	}
	if computePublicConfigsETag(nil) != computePublicConfigsETag([]PublicConfigDTO{}) {
		t.Fatal("expected nil and empty public config slices to produce identical ETags")
	}
	// Verify ETag covers the {items} envelope rather than the legacy bare array.
	var legacyBuf strings.Builder
	_ = json.NewEncoder(&legacyBuf).Encode([]PublicConfigDTO{})
	legacySum := sha256.Sum256([]byte(legacyBuf.String()))
	legacyETag := fmt.Sprintf("%q", hex.EncodeToString(legacySum[:16]))
	if computePublicConfigsETag(nil) == legacyETag {
		t.Fatalf("ETag %s must cover the {items} envelope rather than the bare array", legacyETag)
	}
}

func TestConfigCacheConcurrentInvalidate(t *testing.T) {
	store := newMemoryStore()
	svc := NewService(store)
	ctx := context.Background()

	id := uuid.Must(uuid.NewV7())
	store.configs[id] = ConfigDTO{ID: id, Key: "site.name", Value: "v0", ValueType: ValueTypeString, GroupName: "general", IsPublic: true}

	boolTrue := true
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for j := range 25 {
				if (worker+j)%5 == 0 {
					_, _ = svc.UpdateConfig(ctx, id, &UpdateConfigRequest{
						Value:     "v-" + uuid.NewString()[:4],
						ValueType: ValueTypeString,
						IsPublic:  &boolTrue,
					})
				} else {
					_, _, _ = svc.ListPublicConfigsCached(ctx)
					_, _, _ = svc.LookupString(ctx, "site.name")
				}
			}
		}(i)
	}
	wg.Wait()
}

func TestDictGuardsAndActiveLookup(t *testing.T) {
	store := newMemoryStore()
	svc := NewService(store)
	ctx := context.Background()

	dt, err := svc.CreateDictType(ctx, CreateDictTypeRequest{Code: "order_status", Name: "Order Status"})
	if err != nil {
		t.Fatalf("CreateDictType: %v", err)
	}
	if _, itemErr := svc.CreateDictItem(ctx, dt.ID, &CreateDictItemRequest{Label: "Paid", Value: "paid", Color: "emerald", Status: StatusActive, Remark: "admin-only"}); itemErr != nil {
		t.Fatalf("CreateDictItem active: %v", itemErr)
	}
	if _, itemErr := svc.CreateDictItem(ctx, dt.ID, &CreateDictItemRequest{Label: "Legacy", Value: "legacy", Status: StatusDisabled}); itemErr != nil {
		t.Fatalf("CreateDictItem disabled: %v", itemErr)
	}

	active, err := svc.LookupActiveDictItems(ctx, "ORDER_STATUS")
	if err != nil || len(active) != 1 || active[0].Value != "paid" {
		t.Fatalf("expected only active item 'paid', got %+v err=%v", active, err)
	}
	lookupJSON, err := json.Marshal(active)
	if err != nil {
		t.Fatalf("marshal lookup items: %v", err)
	}
	if strings.Contains(string(lookupJSON), "admin-only") || strings.Contains(string(lookupJSON), `"remark"`) {
		t.Fatalf("dictionary lookup must omit admin remark, got %s", lookupJSON)
	}

	// Disabling dict type hides it from lookup.
	if _, disableErr := svc.UpdateDictType(ctx, dt.ID, UpdateDictTypeRequest{Name: "Order Status", Status: StatusDisabled}); disableErr != nil {
		t.Fatalf("disable dict type: %v", disableErr)
	}
	if _, lookupErr := svc.LookupActiveDictItems(ctx, "order_status"); !apperr.HasCode(lookupErr, CodeDictTypeNotFound) {
		t.Fatalf("expected not found for disabled dict type lookup, got %v", lookupErr)
	}

	// System dict type and item cannot be deleted or disabled.
	sysTypeID := uuid.Must(uuid.NewV7())
	sysItemID := uuid.Must(uuid.NewV7())
	store.types[sysTypeID] = DictTypeDTO{ID: sysTypeID, Code: "common_status", Name: "Common", Status: StatusActive, IsSystem: true}
	store.items[sysItemID] = DictItemDTO{ID: sysItemID, TypeID: sysTypeID, Label: "Enabled", Value: "active", Status: StatusActive, IsSystem: true}

	if _, immErr := svc.UpdateDictType(ctx, sysTypeID, UpdateDictTypeRequest{Name: "Common", Status: StatusDisabled}); !apperr.HasCode(immErr, CodeDictTypeSystemImmutable) {
		t.Fatalf("expected system dict type immutable on disable, got %v", immErr)
	}
	updatedSysType, err := svc.UpdateDictType(ctx, sysTypeID, UpdateDictTypeRequest{Name: "Common Updated", Status: StatusActive})
	if err != nil || updatedSysType.ItemCount != 1 {
		t.Fatalf("expected UpdateDictType to preserve item_count=1, got %+v err=%v", updatedSysType, err)
	}
	if delErr := svc.DeleteDictType(ctx, sysTypeID); !apperr.HasCode(delErr, CodeDictTypeSystemImmutable) {
		t.Fatalf("expected system dict type immutable on delete, got %v", delErr)
	}
	if _, updErr := svc.UpdateDictItem(ctx, sysItemID, &UpdateDictItemRequest{Label: "Enabled", Value: "renamed", Status: StatusActive}); !apperr.HasCode(updErr, CodeDictItemSystemImmutable) {
		t.Fatalf("expected system dict item immutable on value rename, got %v", updErr)
	}
	if _, disErr := svc.UpdateDictItem(ctx, sysItemID, &UpdateDictItemRequest{Label: "Enabled", Value: "active", Status: StatusDisabled}); !apperr.HasCode(disErr, CodeDictItemSystemImmutable) {
		t.Fatalf("expected system dict item immutable on disable, got %v", disErr)
	}
	if delErr := svc.DeleteDictItem(ctx, sysItemID); !apperr.HasCode(delErr, CodeDictItemSystemImmutable) {
		t.Fatalf("expected system dict item immutable on delete, got %v", delErr)
	}

	// Invalid dictionary codes rejected.
	for _, badCode := range []string{"a", "bad code", ".leading", strings.Repeat("a", 65)} {
		if _, valErr := svc.CreateDictType(ctx, CreateDictTypeRequest{Code: badCode, Name: "Bad"}); !apperr.HasCode(valErr, apperr.CodeValidationFailed) {
			t.Fatalf("expected validation error for code %q, got %v", badCode, valErr)
		}
	}

	// Whitespace-only dictionary type names and item labels/values are rejected.
	if _, valErr := svc.CreateDictType(ctx, CreateDictTypeRequest{Code: "ws_type", Name: "   "}); !apperr.HasCode(valErr, apperr.CodeValidationFailed) {
		t.Fatalf("expected validation error for whitespace dict type name, got %v", valErr)
	}
	if _, valErr := svc.UpdateDictType(ctx, dt.ID, UpdateDictTypeRequest{Name: "\t ", Status: StatusActive}); !apperr.HasCode(valErr, apperr.CodeValidationFailed) {
		t.Fatalf("expected validation error for whitespace dict type name on update, got %v", valErr)
	}
	if _, valErr := svc.CreateDictItem(ctx, dt.ID, &CreateDictItemRequest{Label: "  ", Value: "ok"}); !apperr.HasCode(valErr, apperr.CodeValidationFailed) {
		t.Fatalf("expected validation error for whitespace dict item label, got %v", valErr)
	}
	if _, valErr := svc.CreateDictItem(ctx, dt.ID, &CreateDictItemRequest{Label: "OK", Value: "  "}); !apperr.HasCode(valErr, apperr.CodeValidationFailed) {
		t.Fatalf("expected validation error for whitespace dict item value, got %v", valErr)
	}
	if _, valErr := svc.UpdateDictItem(ctx, sysItemID, &UpdateDictItemRequest{Label: "  ", Value: "active", Status: StatusActive}); !apperr.HasCode(valErr, apperr.CodeValidationFailed) {
		t.Fatalf("expected validation error for whitespace dict item label on update, got %v", valErr)
	}

	// Concurrent parent deletion during CreateDictItem surfaces DICT_TYPE_NOT_FOUND, not duplicate conflict.
	raceStore := &dictParentDeleteRaceStore{memoryStore: store}
	raceSvc := NewService(raceStore)
	if _, raceErr := raceSvc.CreateDictItem(ctx, dt.ID, &CreateDictItemRequest{Label: "Orphan", Value: "orphan"}); !apperr.HasCode(raceErr, CodeDictTypeNotFound) {
		t.Fatalf("expected DICT_TYPE_NOT_FOUND when parent disappears before insert, got %v", raceErr)
	}

	// Concurrent is_system flip detected on atomic SQL guard rejection.
	flipStore := &dictSystemFlipRaceStore{memoryStore: newMemoryStore()}
	flipTypeID := uuid.Must(uuid.NewV7())
	flipItemID := uuid.Must(uuid.NewV7())
	flipStore.types[flipTypeID] = DictTypeDTO{ID: flipTypeID, Code: "flip_type", Name: "Flip", Status: StatusActive}
	flipStore.items[flipItemID] = DictItemDTO{ID: flipItemID, TypeID: flipTypeID, Label: "Flip", Value: "flip", Status: StatusActive}
	flipSvc := NewService(flipStore)
	if _, flipErr := flipSvc.UpdateDictType(ctx, flipTypeID, UpdateDictTypeRequest{Name: "Flip", Status: StatusDisabled}); !apperr.HasCode(flipErr, CodeDictTypeSystemImmutable) {
		t.Fatalf("expected concurrent is_system reject on UpdateDictType, got %v", flipErr)
	}
	flipStore.types[flipTypeID] = DictTypeDTO{ID: flipTypeID, Code: "flip_type", Name: "Flip", Status: StatusActive}
	if flipErr := flipSvc.DeleteDictType(ctx, flipTypeID); !apperr.HasCode(flipErr, CodeDictTypeSystemImmutable) {
		t.Fatalf("expected concurrent is_system reject on DeleteDictType, got %v", flipErr)
	}
	if _, flipErr := flipSvc.UpdateDictItem(ctx, flipItemID, &UpdateDictItemRequest{Label: "Flip", Value: "renamed", Status: StatusActive}); !apperr.HasCode(flipErr, CodeDictItemSystemImmutable) {
		t.Fatalf("expected concurrent is_system reject on UpdateDictItem, got %v", flipErr)
	}
	flipStore.items[flipItemID] = DictItemDTO{ID: flipItemID, TypeID: flipTypeID, Label: "Flip", Value: "flip", Status: StatusActive}
	if flipErr := flipSvc.DeleteDictItem(ctx, flipItemID); !apperr.HasCode(flipErr, CodeDictItemSystemImmutable) {
		t.Fatalf("expected concurrent is_system reject on DeleteDictItem, got %v", flipErr)
	}
}

type configSystemFlipRaceStore struct {
	*memoryStore
}

func (s *configSystemFlipRaceStore) DeleteConfig(_ context.Context, id uuid.UUID) (int64, error) {
	c := s.configs[id]
	c.IsSystem = true
	s.configs[id] = c
	return 0, nil
}

type dictParentDeleteRaceStore struct {
	*memoryStore
}

func (s *dictParentDeleteRaceStore) CreateDictItem(_ context.Context, arg *sysconfigdb.CreateDictItemParams) (DictItemDTO, error) {
	delete(s.types, arg.TypeID)
	return DictItemDTO{}, apperr.Conflict(apperr.CodeConflict, "foreign key violation")
}

type dictSystemFlipRaceStore struct {
	*memoryStore
}

func (s *dictSystemFlipRaceStore) UpdateDictType(ctx context.Context, arg *sysconfigdb.UpdateDictTypeParams) (DictTypeDTO, error) {
	dt := s.types[arg.ID]
	dt.IsSystem = true
	s.types[arg.ID] = dt
	return s.memoryStore.UpdateDictType(ctx, arg)
}

func (s *dictSystemFlipRaceStore) DeleteDictType(ctx context.Context, id uuid.UUID) (int64, error) {
	dt := s.types[id]
	dt.IsSystem = true
	s.types[id] = dt
	return s.memoryStore.DeleteDictType(ctx, id)
}

func (s *dictSystemFlipRaceStore) UpdateDictItem(ctx context.Context, arg *sysconfigdb.UpdateDictItemParams) (DictItemDTO, error) {
	item := s.items[arg.ID]
	item.IsSystem = true
	s.items[arg.ID] = item
	return s.memoryStore.UpdateDictItem(ctx, arg)
}

func (s *dictSystemFlipRaceStore) DeleteDictItem(ctx context.Context, id uuid.UUID) (int64, error) {
	item := s.items[id]
	item.IsSystem = true
	s.items[id] = item
	return s.memoryStore.DeleteDictItem(ctx, id)
}

func TestConfigCacheTTLExpiryAndBounds(t *testing.T) {
	store := newMemoryStore()
	svc := NewService(store)
	now := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }
	svc.cacheTTL = 10 * time.Second
	ctx := context.Background()

	id := uuid.Must(uuid.NewV7())
	store.configs[id] = ConfigDTO{ID: id, Key: "site.name", Value: "v1", ValueType: ValueTypeString, GroupName: "general", IsPublic: true}

	val, found, err := svc.LookupString(ctx, "site.name")
	if err != nil || !found || val != "v1" {
		t.Fatalf("initial LookupString: val=%q found=%v err=%v", val, found, err)
	}
	if _, _, pubErr := svc.ListPublicConfigsCached(ctx); pubErr != nil {
		t.Fatalf("initial ListPublicConfigsCached: %v", pubErr)
	}

	// Simulate an out-of-band update on another instance.
	store.mu.Lock()
	cfg := store.configs[id]
	cfg.Value = "v2"
	store.configs[id] = cfg
	store.mu.Unlock()

	// Still cached before TTL expires.
	if cachedVal, _, _ := svc.LookupString(ctx, "site.name"); cachedVal != "v1" {
		t.Fatalf("expected cached v1 before TTL, got %q", cachedVal)
	}

	// Advance past TTL: both lookup and public config caches refresh.
	now = now.Add(11 * time.Second)
	if refreshedVal, _, refreshErr := svc.LookupString(ctx, "site.name"); refreshErr != nil || refreshedVal != "v2" {
		t.Fatalf("expected refreshed v2 after TTL, got %q err=%v", refreshedVal, refreshErr)
	}
	pub, _, err := svc.ListPublicConfigsCached(ctx)
	if err != nil || len(pub) != 1 || pub[0].Value != "v2" {
		t.Fatalf("expected refreshed public config v2 after TTL, got %+v err=%v", pub, err)
	}

	// Negative lookups must stay bounded by maxCachedKeyCounts.
	for i := range maxCachedKeyCounts + 40 {
		_, _, _ = svc.LookupString(ctx, fmt.Sprintf("missing.key.%d", i))
	}
	svc.cacheMu.RLock()
	size := len(svc.cache.byKey)
	svc.cacheMu.RUnlock()
	if size > maxCachedKeyCounts {
		t.Fatalf("expected byKey cache bounded to %d, got %d", maxCachedKeyCounts, size)
	}
}

func TestPolicyValidationAndCrossFieldConstraints(t *testing.T) {
	ctx := context.Background()
	store := newMemoryStore()
	svc := NewService(store)

	// Email allowlist normalizes and deduplicates domains.
	domCfg, err := svc.CreateConfig(ctx, &CreateConfigRequest{
		Key:       "security.allowed_email_domains",
		Value:     `["@Corp.COM", " sub.corp.com ", "corp.com"]`,
		ValueType: ValueTypeJSON,
		GroupName: "security",
	})
	if err != nil {
		t.Fatalf("CreateConfig allowed_email_domains: %v", err)
	}
	if domCfg.Value != `["corp.com","sub.corp.com"]` {
		t.Fatalf("expected normalized domains JSON, got %q", domCfg.Value)
	}
	if got, found, lookupErr := svc.LookupStringSlice(ctx, "security.allowed_email_domains"); lookupErr != nil || !found || len(got) != 2 {
		t.Fatalf("LookupStringSlice: got=%v found=%v err=%v", got, found, lookupErr)
	}

	// Cross-field storage size constraint: avatar <= upload.
	if _, err = svc.CreateConfig(ctx, &CreateConfigRequest{
		Key:       "storage.max_upload_bytes",
		Value:     "4096",
		ValueType: ValueTypeNumber,
		GroupName: "storage",
	}); err != nil {
		t.Fatalf("CreateConfig storage.max_upload_bytes: %v", err)
	}
	if _, err = svc.CreateConfig(ctx, &CreateConfigRequest{
		Key:       "storage.max_avatar_bytes",
		Value:     "8192",
		ValueType: ValueTypeNumber,
		GroupName: "storage",
	}); err == nil || !apperr.HasCode(err, CodeConfigValueInvalid) {
		t.Fatalf("expected cross-field CONFIG_VALUE_INVALID for avatar > upload, got %v", err)
	}
	if _, err = svc.CreateConfig(ctx, &CreateConfigRequest{
		Key:       "storage.max_avatar_bytes",
		Value:     "2048",
		ValueType: ValueTypeNumber,
		GroupName: "storage",
	}); err != nil {
		t.Fatalf("CreateConfig storage.max_avatar_bytes valid: %v", err)
	}

	// Cross-field login lockout constraint: base <= max.
	if _, err = svc.CreateConfig(ctx, &CreateConfigRequest{
		Key:       "security.login_lock_base_seconds",
		Value:     "60",
		ValueType: ValueTypeNumber,
		GroupName: "security",
	}); err != nil {
		t.Fatalf("CreateConfig login_lock_base_seconds: %v", err)
	}
	if _, err = svc.CreateConfig(ctx, &CreateConfigRequest{
		Key:       "security.login_lock_max_seconds",
		Value:     "30",
		ValueType: ValueTypeNumber,
		GroupName: "security",
	}); err == nil || !apperr.HasCode(err, CodeConfigValueInvalid) {
		t.Fatalf("expected cross-field CONFIG_VALUE_INVALID for lock_max < lock_base, got %v", err)
	}

	// Audit log retention floor blocks dangerous values below 30 days.
	if _, err = svc.CreateConfig(ctx, &CreateConfigRequest{
		Key:       "retention.audit_log_days",
		Value:     "7",
		ValueType: ValueTypeNumber,
		GroupName: "retention",
	}); err == nil || !apperr.HasCode(err, CodeConfigValueInvalid) {
		t.Fatalf("expected CONFIG_VALUE_INVALID for audit_log_days=7, got %v", err)
	}

	// BatchUpsertConfigs allows paired updates in any order and validates post-write state.
	batchRes, err := svc.BatchUpsertConfigs(ctx, &BatchUpsertConfigsRequest{
		Items: []BatchUpsertConfigItem{
			{
				Key:       "security.login_lock_base_seconds",
				Value:     "120",
				ValueType: ValueTypeNumber,
				GroupName: "security",
			},
			{
				Key:       "security.login_lock_max_seconds",
				Value:     "300",
				ValueType: ValueTypeNumber,
				GroupName: "security",
			},
		},
	})
	if err != nil || len(batchRes) != 2 {
		t.Fatalf("BatchUpsertConfigs valid pair: len=%d err=%v", len(batchRes), err)
	}

	// BatchUpsertConfigs rejects creating unknown keys without config:create.
	if _, err = svc.BatchUpsertConfigs(ctx, &BatchUpsertConfigsRequest{
		Items: []BatchUpsertConfigItem{
			{
				Key:       "custom.unknown_key",
				Value:     "abc",
				ValueType: ValueTypeString,
			},
		},
	}); err == nil || !apperr.HasCode(err, CodeConfigNotFound) {
		t.Fatalf("expected CONFIG_NOT_FOUND for unknown key in batch upsert, got %v", err)
	}

	// BatchUpsertConfigs rejects duplicate keys in the same payload.
	if _, err = svc.BatchUpsertConfigs(ctx, &BatchUpsertConfigsRequest{
		Items: []BatchUpsertConfigItem{
			{Key: "retention.notification_days", Value: "14", ValueType: ValueTypeNumber},
			{Key: "RETENTION.NOTIFICATION_DAYS", Value: "30", ValueType: ValueTypeNumber},
		},
	}); err == nil || !apperr.HasCode(err, CodeConfigValueInvalid) {
		t.Fatalf("expected CONFIG_VALUE_INVALID for duplicate keys in batch upsert, got %v", err)
	}

	// Only the 5 public password policy keys are exempt from IsSensitiveKey.
	// Private policy keys (including auth.refresh_token_ttl_hours) must reject is_public=true.
	for _, policyKey := range []string{
		"security.password_min_length",
		"security.password_require_uppercase",
		"security.password_require_lowercase",
		"security.password_require_digit",
		"security.password_require_symbol",
	} {
		if IsSensitiveKey(policyKey) {
			t.Fatalf("%q must not be classified sensitive", policyKey)
		}
	}
	if !IsSensitiveKey("auth.refresh_token_ttl_hours") {
		t.Fatal("auth.refresh_token_ttl_hours must remain classified sensitive")
	}

	boolTrue := true
	boolFalse := false
	for _, privateKey := range []string{
		"security.allowed_email_domains",
		"security.login_max_attempts",
		"security.login_lock_base_seconds",
		"security.login_lock_max_seconds",
		"auth.refresh_token_ttl_hours",
		"storage.max_upload_bytes",
		"retention.audit_log_days",
	} {
		val, valType := "100", ValueTypeNumber
		if privateKey == "security.allowed_email_domains" {
			val, valType = "[]", ValueTypeJSON
		}
		if _, pubErr := svc.BatchUpsertConfigs(ctx, &BatchUpsertConfigsRequest{
			Items: []BatchUpsertConfigItem{
				{Key: privateKey, Value: val, ValueType: valType, IsPublic: &boolTrue},
			},
		}); !apperr.HasCode(pubErr, CodeConfigSensitivePublic) {
			t.Fatalf("expected CONFIG_SENSITIVE_PUBLIC for %q with is_public=true, got %v", privateKey, pubErr)
		}
	}

	// Feature switches stay publicly exposable through the batch endpoint (anonymous bootstrap).
	for _, featureKey := range []string{"feature.registration_enabled", "feature.oauth_enabled"} {
		if _, featErr := svc.BatchUpsertConfigs(ctx, &BatchUpsertConfigsRequest{
			Items: []BatchUpsertConfigItem{
				{Key: featureKey, Value: "true", ValueType: ValueTypeBoolean, GroupName: "feature", IsPublic: &boolTrue},
			},
		}); featErr != nil {
			t.Fatalf("expected public feature switch %q batch upsert to succeed, got %v", featureKey, featErr)
		}
	}

	policyBatch, err := svc.BatchUpsertConfigs(ctx, &BatchUpsertConfigsRequest{
		Items: []BatchUpsertConfigItem{
			{Key: "security.password_require_uppercase", Value: "true", ValueType: ValueTypeBoolean, GroupName: "security", IsPublic: &boolTrue},
			{Key: "security.password_require_lowercase", Value: "true", ValueType: ValueTypeBoolean, GroupName: "security", IsPublic: &boolTrue},
			{Key: "security.password_require_digit", Value: "true", ValueType: ValueTypeBoolean, GroupName: "security", IsPublic: &boolTrue},
			{Key: "security.password_require_symbol", Value: "true", ValueType: ValueTypeBoolean, GroupName: "security", IsPublic: &boolTrue},
			{Key: "auth.refresh_token_ttl_hours", Value: "48", ValueType: ValueTypeNumber, GroupName: "security", IsPublic: &boolFalse},
		},
	})
	if err != nil {
		t.Fatalf("BatchUpsertConfigs security policy keys: %v", err)
	}
	for _, item := range policyBatch {
		if !item.IsSystem {
			t.Fatalf("expected initialized policy key %q to have is_system=true", item.Key)
		}
	}

	// Omitting is_public in BatchUpsertConfigs must preserve existing IsPublic=true.
	preserved, err := svc.BatchUpsertConfigs(ctx, &BatchUpsertConfigsRequest{
		Items: []BatchUpsertConfigItem{
			{Key: "security.password_require_uppercase", Value: "false", ValueType: ValueTypeBoolean},
		},
	})
	if err != nil {
		t.Fatalf("BatchUpsertConfigs omit is_public: %v", err)
	}
	if !preserved[0].IsPublic {
		t.Fatal("expected omitting is_public to preserve existing IsPublic=true")
	}

	// BatchUpsertConfigs rejects changing value_type of an existing is_system=true parameter.
	sysNameID := uuid.Must(uuid.NewV7())
	store.configs[sysNameID] = ConfigDTO{
		ID:        sysNameID,
		Key:       KeySiteName,
		Value:     "Tianshu",
		ValueType: ValueTypeString,
		GroupName: "general",
		IsPublic:  true,
		IsSystem:  true,
	}
	if _, immErr := svc.BatchUpsertConfigs(ctx, &BatchUpsertConfigsRequest{
		Items: []BatchUpsertConfigItem{
			{Key: KeySiteName, Value: "123", ValueType: ValueTypeNumber},
		},
	}); !apperr.HasCode(immErr, CodeConfigSystemImmutable) {
		t.Fatalf("expected CONFIG_SYSTEM_IMMUTABLE for system value_type change in batch upsert, got %v", immErr)
	}

	// Malformed JSON in an existing string-slice key must return an error so allowlists fail closed.
	corruptRow, err := svc.GetConfigByKey(ctx, "security.allowed_email_domains")
	if err != nil {
		t.Fatalf("GetConfigByKey allowed_email_domains: %v", err)
	}
	corruptRow.Value = `["corp.com"`
	store.configs[corruptRow.ID] = corruptRow
	svc.invalidateCache()
	if _, _, sliceErr := svc.LookupStringSlice(ctx, "security.allowed_email_domains"); sliceErr == nil {
		t.Fatal("expected LookupStringSlice to return an error for malformed JSON")
	}
}

type stubLogoManager struct {
	mu          sync.Mutex
	files       map[uuid.UUID][]byte
	softDeleted []uuid.UUID
	maxBytes    int64
	openCalls   int
}

func newStubLogoManager() *stubLogoManager {
	return &stubLogoManager{
		files:    make(map[uuid.UUID][]byte),
		maxBytes: 2 << 20,
	}
}

func (m *stubLogoManager) UploadLogo(_ context.Context, _ uuid.UUID, _ string, r io.Reader) (uuid.UUID, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return uuid.Nil, err
	}
	id := uuid.Must(uuid.NewV7())
	m.mu.Lock()
	m.files[id] = data
	m.mu.Unlock()
	return id, nil
}

func (m *stubLogoManager) GetLogoMeta(_ context.Context, fileID uuid.UUID) (SiteLogoMeta, error) {
	m.mu.Lock()
	data, ok := m.files[fileID]
	m.mu.Unlock()
	if !ok {
		return SiteLogoMeta{}, apperr.NotFound("FILE_NOT_FOUND", "file not found")
	}
	sum := sha256.Sum256(data)
	return SiteLogoMeta{
		FileID:       fileID,
		OriginalName: "logo.png",
		MIMEType:     "image/png",
		SizeBytes:    int64(len(data)),
		SHA256:       hex.EncodeToString(sum[:]),
	}, nil
}

func (m *stubLogoManager) OpenLogo(_ context.Context, fileID uuid.UUID) (SiteLogoStream, error) {
	m.mu.Lock()
	m.openCalls++
	data, ok := m.files[fileID]
	m.mu.Unlock()
	if !ok {
		return SiteLogoStream{}, apperr.NotFound("FILE_NOT_FOUND", "file not found")
	}
	sum := sha256.Sum256(data)
	return SiteLogoStream{
		FileID:       fileID,
		OriginalName: "logo.png",
		MIMEType:     "image/png",
		SizeBytes:    int64(len(data)),
		SHA256:       hex.EncodeToString(sum[:]),
		Reader:       io.NopCloser(bytes.NewReader(data)),
	}, nil
}

func (m *stubLogoManager) MaxLogoBytes(_ context.Context) int64 {
	return m.maxBytes
}

func (m *stubLogoManager) SoftDeleteLogo(_ context.Context, fileID uuid.UUID) {
	m.mu.Lock()
	m.softDeleted = append(m.softDeleted, fileID)
	delete(m.files, fileID)
	m.mu.Unlock()
}

type failingUpdateStore struct {
	*memoryStore
	failCreate bool
}

func (f *failingUpdateStore) CreateConfig(ctx context.Context, arg *sysconfigdb.CreateConfigParams) (ConfigDTO, error) {
	if f.failCreate {
		return ConfigDTO{}, errors.New("simulated db failure")
	}
	return f.memoryStore.CreateConfig(ctx, arg)
}

func TestSiteLogoLifecycleDerivedPublicConfigAndGuards(t *testing.T) {
	ctx := context.Background()
	store := newMemoryStore()
	logoMgr := newStubLogoManager()
	svc := NewService(store).WithLogoManager(logoMgr)
	actorID := uuid.Must(uuid.NewV7())

	// Seed site.name as public config.
	siteNameID := uuid.Must(uuid.NewV7())
	store.configs[siteNameID] = ConfigDTO{
		ID:        siteNameID,
		Key:       KeySiteName,
		Value:     "Tianshu",
		ValueType: ValueTypeString,
		GroupName: "general",
		IsPublic:  true,
		IsSystem:  true,
	}

	// Initially no custom logo: OpenSiteLogo returns 404 and public configs omit site.logo_url.
	if _, err := svc.OpenSiteLogo(ctx); !apperr.HasCode(err, CodeSiteLogoNotFound) {
		t.Fatalf("expected CONFIG_LOGO_NOT_FOUND before upload, got %v", err)
	}
	pubBefore, etagBefore, err := svc.ListPublicConfigsCached(ctx)
	if err != nil {
		t.Fatalf("ListPublicConfigsCached before upload: %v", err)
	}
	if len(pubBefore) != 1 || pubBefore[0].Key != KeySiteName {
		t.Fatalf("unexpected public configs before upload: %+v", pubBefore)
	}

	// Upload first logo -> persists site.logo_file_id (private, system) and exposes derived site.logo_url.
	resp1, err := svc.UploadSiteLogo(ctx, actorID, "logo1.png", bytes.NewReader([]byte("png-1")))
	if err != nil {
		t.Fatalf("UploadSiteLogo first: %v", err)
	}
	if !strings.HasPrefix(resp1.LogoURL, "/api/v1/configs/public/logo?v=") {
		t.Fatalf("unexpected LogoURL: %q", resp1.LogoURL)
	}
	storedCfg, err := svc.GetConfigByKey(ctx, KeySiteLogoFileID)
	if err != nil || storedCfg.IsPublic || !storedCfg.IsSystem {
		t.Fatalf("site.logo_file_id must be private & system-owned: cfg=%+v err=%v", storedCfg, err)
	}
	firstFileID := uuid.MustParse(storedCfg.Value)

	pubAfter1, etagAfter1, err := svc.ListPublicConfigsCached(ctx)
	if err != nil {
		t.Fatalf("ListPublicConfigsCached after first upload: %v", err)
	}
	if etagAfter1 == etagBefore || len(pubAfter1) != 2 {
		t.Fatalf("expected derived site.logo_url and fresh ETag: items=%+v etag=%s->%s", pubAfter1, etagBefore, etagAfter1)
	}
	if pubAfter1[0].Key != PublicKeySiteLogoURL || pubAfter1[0].Value != resp1.LogoURL {
		t.Fatalf("expected derived site.logo_url=%q, got %+v", resp1.LogoURL, pubAfter1)
	}

	// OpenSiteLogo streams the uploaded bytes.
	stream, err := svc.OpenSiteLogo(ctx)
	if err != nil {
		t.Fatalf("OpenSiteLogo: %v", err)
	}
	body, _ := io.ReadAll(stream.Reader)
	_ = stream.Reader.Close()
	if string(body) != "png-1" || stream.FileID != firstFileID {
		t.Fatalf("OpenSiteLogo mismatch: fileID=%s body=%q", stream.FileID, string(body))
	}

	// Manual CRUD attempts against managed logo keys must be rejected.
	if _, createErr := svc.CreateConfig(ctx, &CreateConfigRequest{
		Key:       PublicKeySiteLogoURL,
		Value:     "https://evil.example/logo.png",
		ValueType: ValueTypeString,
		IsPublic:  true,
	}); !apperr.HasCode(createErr, CodeConfigSystemImmutable) {
		t.Fatalf("expected CONFIG_SYSTEM_IMMUTABLE creating site.logo_url, got %v", createErr)
	}
	boolFalse := false
	if _, updateErr := svc.UpdateConfig(ctx, storedCfg.ID, &UpdateConfigRequest{
		Value:     uuid.Must(uuid.NewV7()).String(),
		ValueType: ValueTypeString,
		IsPublic:  &boolFalse,
	}); !apperr.HasCode(updateErr, CodeConfigSystemImmutable) {
		t.Fatalf("expected CONFIG_SYSTEM_IMMUTABLE updating site.logo_file_id, got %v", updateErr)
	}
	if _, batchErr := svc.BatchUpsertConfigs(ctx, &BatchUpsertConfigsRequest{
		Items: []BatchUpsertConfigItem{
			{Key: KeySiteLogoFileID, Value: "", ValueType: ValueTypeString},
		},
	}); !apperr.HasCode(batchErr, CodeConfigSystemImmutable) {
		t.Fatalf("expected CONFIG_SYSTEM_IMMUTABLE batch-upserting site.logo_file_id, got %v", batchErr)
	}

	// Upload replacement logo -> soft-deletes the superseded logo file and updates derived URL.
	resp2, err := svc.UploadSiteLogo(ctx, actorID, "logo2.png", bytes.NewReader([]byte("png-2")))
	if err != nil {
		t.Fatalf("UploadSiteLogo second: %v", err)
	}
	if resp2.LogoURL == resp1.LogoURL {
		t.Fatalf("expected new cache-busted LogoURL, got %q", resp2.LogoURL)
	}
	if len(logoMgr.softDeleted) != 1 || logoMgr.softDeleted[0] != firstFileID {
		t.Fatalf("expected first logo %s to be soft-deleted, got %+v", firstFileID, logoMgr.softDeleted)
	}
	secondCfg, _ := svc.GetConfigByKey(ctx, KeySiteLogoFileID)
	secondFileID := uuid.MustParse(secondCfg.Value)

	// DeleteSiteLogo clears site.logo_file_id, soft-deletes active file, and removes site.logo_url from public configs.
	delResp, err := svc.DeleteSiteLogo(ctx)
	if err != nil {
		t.Fatalf("DeleteSiteLogo: %v", err)
	}
	if delResp.LogoURL != "" {
		t.Fatalf("expected empty logo_url after delete, got %q", delResp.LogoURL)
	}
	if len(logoMgr.softDeleted) != 2 || logoMgr.softDeleted[1] != secondFileID {
		t.Fatalf("expected second logo %s to be soft-deleted, got %+v", secondFileID, logoMgr.softDeleted)
	}
	pubAfterDel, _, err := svc.ListPublicConfigsCached(ctx)
	if err != nil {
		t.Fatalf("ListPublicConfigsCached after delete: %v", err)
	}
	if len(pubAfterDel) != 1 || pubAfterDel[0].Key != KeySiteName {
		t.Fatalf("expected site.logo_url to disappear after delete, got %+v", pubAfterDel)
	}

	// DB write failure after file upload rolls back by soft-deleting the newly uploaded object.
	failStore := &failingUpdateStore{memoryStore: newMemoryStore(), failCreate: true}
	failLogoMgr := newStubLogoManager()
	failSvc := NewService(failStore).WithLogoManager(failLogoMgr)
	if _, failErr := failSvc.UploadSiteLogo(ctx, actorID, "orphan.png", bytes.NewReader([]byte("png-3"))); failErr == nil {
		t.Fatal("expected UploadSiteLogo to propagate DB error")
	}
	if len(failLogoMgr.softDeleted) != 1 {
		t.Fatalf("expected orphaned upload to be soft-deleted on DB failure, got %+v", failLogoMgr.softDeleted)
	}
}
