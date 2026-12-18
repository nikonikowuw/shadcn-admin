package sysconfig

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/sysconfig/internal/sysconfigdb"
	"tianshu/server/internal/platform/apperr"
)

type memoryStore struct {
	configs map[uuid.UUID]ConfigDTO
	types   map[uuid.UUID]DictTypeDTO
	items   map[uuid.UUID]DictItemDTO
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

func (m *memoryStore) ListPublicConfigs(_ context.Context) ([]PublicConfigDTO, error) {
	out := make([]PublicConfigDTO, 0)
	for _, c := range m.configs {
		if c.IsPublic {
			out = append(out, PublicConfigDTO{Key: c.Key, Value: c.Value, ValueType: c.ValueType})
		}
	}
	return out, nil
}

func (m *memoryStore) GetConfigByID(_ context.Context, id uuid.UUID) (ConfigDTO, error) {
	c, ok := m.configs[id]
	if !ok {
		return ConfigDTO{}, apperr.NotFound(apperr.CodeNotFound, "not found")
	}
	return c, nil
}

func (m *memoryStore) GetConfigByKey(_ context.Context, key string) (ConfigDTO, error) {
	for _, c := range m.configs {
		if strings.EqualFold(c.Key, key) {
			return c, nil
		}
	}
	return ConfigDTO{}, apperr.NotFound(apperr.CodeNotFound, "not found")
}

func (m *memoryStore) CreateConfig(_ context.Context, arg *sysconfigdb.CreateConfigParams) (ConfigDTO, error) {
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
	}
	m.configs[dto.ID] = dto
	return dto, nil
}

func (m *memoryStore) UpdateConfig(_ context.Context, arg *sysconfigdb.UpdateConfigParams) (ConfigDTO, error) {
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
	dt.Name = arg.Name
	dt.Description = arg.Description
	dt.Status = arg.Status
	m.types[arg.ID] = dt
	return dt, nil
}

func (m *memoryStore) DeleteDictType(_ context.Context, id uuid.UUID) (int64, error) {
	if _, ok := m.types[id]; !ok {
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

func (m *memoryStore) ListActiveDictItemsByTypeCode(_ context.Context, code string) ([]DictItemDTO, error) {
	var target *DictTypeDTO
	for _, dt := range m.types {
		if strings.EqualFold(dt.Code, code) && dt.Status == StatusActive {
			copyDT := dt
			target = &copyDT
			break
		}
	}
	if target == nil {
		return []DictItemDTO{}, nil
	}
	out := make([]DictItemDTO, 0)
	for _, item := range m.items {
		if item.TypeID == target.ID && item.Status == StatusActive {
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
	if _, ok := m.items[id]; !ok {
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
	if _, err := svc.CreateConfig(ctx, &CreateConfigRequest{Key: "bad key!", ValueType: ValueTypeString}); !isAppErrCode(err, apperr.CodeValidationFailed) {
		t.Fatalf("expected validation error for bad key, got %v", err)
	}

	// Typed value validation.
	if _, err := svc.CreateConfig(ctx, &CreateConfigRequest{Key: "flag.a", Value: "yes", ValueType: ValueTypeBoolean}); !isAppErrCode(err, CodeConfigValueInvalid) {
		t.Fatalf("expected invalid boolean error, got %v", err)
	}
	if _, err := svc.CreateConfig(ctx, &CreateConfigRequest{Key: "num.a", Value: "NaN", ValueType: ValueTypeNumber}); !isAppErrCode(err, CodeConfigValueInvalid) {
		t.Fatalf("expected invalid number error, got %v", err)
	}
	if _, err := svc.CreateConfig(ctx, &CreateConfigRequest{Key: "json.a", Value: "{bad", ValueType: ValueTypeJSON}); !isAppErrCode(err, CodeConfigValueInvalid) {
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
	if _, dupErr := svc.CreateConfig(ctx, &CreateConfigRequest{Key: "FEATURE.DEMO", Value: "false", ValueType: ValueTypeBoolean}); !isAppErrCode(dupErr, CodeConfigAlreadyExists) {
		t.Fatalf("expected conflict error, got %v", dupErr)
	}

	// System config allows value updates, blocks type change and deletion.
	sysID := uuid.Must(uuid.NewV7())
	store.configs[sysID] = ConfigDTO{ID: sysID, Key: "site.name", Value: "Tianshu", ValueType: ValueTypeString, GroupName: "general", IsSystem: true}
	if _, immErr := svc.UpdateConfig(ctx, sysID, UpdateConfigRequest{Value: "123", ValueType: ValueTypeNumber}); !isAppErrCode(immErr, CodeConfigSystemImmutable) {
		t.Fatalf("expected system immutable on type change, got %v", immErr)
	}
	if delErr := svc.DeleteConfig(ctx, sysID); !isAppErrCode(delErr, CodeConfigSystemImmutable) {
		t.Fatalf("expected system immutable on delete, got %v", delErr)
	}
	updated, err := svc.UpdateConfig(ctx, sysID, UpdateConfigRequest{Value: "Acme Console", ValueType: ValueTypeString, IsPublic: true})
	if err != nil || updated.Value != "Acme Console" {
		t.Fatalf("expected system config value update to succeed, got %+v err=%v", updated, err)
	}
}

func TestDictGuardsAndActiveLookup(t *testing.T) {
	store := newMemoryStore()
	svc := NewService(store)
	ctx := context.Background()

	dt, err := svc.CreateDictType(ctx, CreateDictTypeRequest{Code: "order_status", Name: "Order Status"})
	if err != nil {
		t.Fatalf("CreateDictType: %v", err)
	}
	if _, itemErr := svc.CreateDictItem(ctx, dt.ID, &CreateDictItemRequest{Label: "Paid", Value: "paid", Color: "emerald", Status: StatusActive}); itemErr != nil {
		t.Fatalf("CreateDictItem active: %v", itemErr)
	}
	if _, itemErr := svc.CreateDictItem(ctx, dt.ID, &CreateDictItemRequest{Label: "Legacy", Value: "legacy", Status: StatusDisabled}); itemErr != nil {
		t.Fatalf("CreateDictItem disabled: %v", itemErr)
	}

	active, err := svc.LookupActiveDictItems(ctx, "ORDER_STATUS")
	if err != nil || len(active) != 1 || active[0].Value != "paid" {
		t.Fatalf("expected only active item 'paid', got %+v err=%v", active, err)
	}

	// Disabling dict type hides it from lookup.
	if _, err := svc.UpdateDictType(ctx, dt.ID, UpdateDictTypeRequest{Name: "Order Status", Status: StatusDisabled}); err != nil {
		t.Fatalf("disable dict type: %v", err)
	}
	if _, err := svc.LookupActiveDictItems(ctx, "order_status"); !isAppErrCode(err, CodeDictTypeNotFound) {
		t.Fatalf("expected not found for disabled dict type lookup, got %v", err)
	}

	// System dict type and item cannot be deleted or disabled.
	sysTypeID := uuid.Must(uuid.NewV7())
	sysItemID := uuid.Must(uuid.NewV7())
	store.types[sysTypeID] = DictTypeDTO{ID: sysTypeID, Code: "common_status", Name: "Common", Status: StatusActive, IsSystem: true}
	store.items[sysItemID] = DictItemDTO{ID: sysItemID, TypeID: sysTypeID, Label: "Enabled", Value: "active", Status: StatusActive, IsSystem: true}

	if _, err := svc.UpdateDictType(ctx, sysTypeID, UpdateDictTypeRequest{Name: "Common", Status: StatusDisabled}); !isAppErrCode(err, CodeDictTypeSystemImmutable) {
		t.Fatalf("expected system dict type immutable on disable, got %v", err)
	}
	if err := svc.DeleteDictType(ctx, sysTypeID); !isAppErrCode(err, CodeDictTypeSystemImmutable) {
		t.Fatalf("expected system dict type immutable on delete, got %v", err)
	}
	if _, err := svc.UpdateDictItem(ctx, sysItemID, &UpdateDictItemRequest{Label: "Enabled", Value: "renamed", Status: StatusActive}); !isAppErrCode(err, CodeDictItemSystemImmutable) {
		t.Fatalf("expected system dict item immutable on value rename, got %v", err)
	}
	if err := svc.DeleteDictItem(ctx, sysItemID); !isAppErrCode(err, CodeDictItemSystemImmutable) {
		t.Fatalf("expected system dict item immutable on delete, got %v", err)
	}
}
