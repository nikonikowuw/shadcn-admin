package sysconfig

import (
	"context"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/sysconfig/internal/sysconfigdb"
	"tianshu/server/internal/platform/apperr"
)

var (
	configKeyPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{1,99}$`)
	dictCodePattern  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:-]{1,63}$`)
)

// Store defines the persistence contract required by Service.
type Store interface {
	ListConfigs(ctx context.Context, group, search string) ([]ConfigDTO, error)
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

// Service implements validation, system-entry protection, and CRUD for system configs and dictionaries.
type Service struct {
	repo Store
}

// NewService constructs a sysconfig Service.
func NewService(repo Store) *Service {
	return &Service{repo: repo}
}

// ListConfigs returns parameters matching optional filters.
func (s *Service) ListConfigs(ctx context.Context, group, search string) ([]ConfigDTO, error) {
	return s.repo.ListConfigs(ctx, strings.TrimSpace(group), strings.TrimSpace(search))
}

// ListPublicConfigs returns parameters marked public for unauthenticated consumers.
func (s *Service) ListPublicConfigs(ctx context.Context) ([]PublicConfigDTO, error) {
	return s.repo.ListPublicConfigs(ctx)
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

// CreateConfig validates and creates a new dynamic parameter.
func (s *Service) CreateConfig(ctx context.Context, req *CreateConfigRequest) (ConfigDTO, error) {
	key := strings.TrimSpace(req.Key)
	if !configKeyPattern.MatchString(key) {
		return ConfigDTO{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "key", Tag: "pattern"}})
	}
	valueType := strings.ToLower(strings.TrimSpace(req.ValueType))
	normalizedValue, err := normalizeAndValidateValue(valueType, req.Value)
	if err != nil {
		return ConfigDTO{}, err
	}
	group := strings.TrimSpace(req.GroupName)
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
	return item, nil
}

// UpdateConfig validates and updates an existing dynamic parameter.
func (s *Service) UpdateConfig(ctx context.Context, id uuid.UUID, req UpdateConfigRequest) (ConfigDTO, error) {
	existing, err := s.repo.GetConfigByID(ctx, id)
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return ConfigDTO{}, errConfigNotFound()
		}
		return ConfigDTO{}, err
	}

	valueType := strings.ToLower(strings.TrimSpace(req.ValueType))
	if existing.IsSystem && valueType != existing.ValueType {
		return ConfigDTO{}, errConfigSystemImmutable()
	}

	normalizedValue, err := normalizeAndValidateValue(valueType, req.Value)
	if err != nil {
		return ConfigDTO{}, err
	}
	group := strings.TrimSpace(req.GroupName)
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
			return ConfigDTO{}, errConfigNotFound()
		}
		return ConfigDTO{}, err
	}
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
		return errConfigNotFound()
	}
	return nil
}

// ListDictTypes returns dictionary types matching optional filters.
func (s *Service) ListDictTypes(ctx context.Context, search, status string) ([]DictTypeDTO, error) {
	return s.repo.ListDictTypes(ctx, strings.TrimSpace(search), strings.ToLower(strings.TrimSpace(status)))
}

// CreateDictType creates a new dictionary type.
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

// LookupActiveDictItems returns active enum items for an active dictionary type code.
func (s *Service) LookupActiveDictItems(ctx context.Context, code string) ([]DictItemDTO, error) {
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
	return s.repo.ListActiveDictItemsByTypeCode(ctx, dt.Code)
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
		return errDictItemNotFound()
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
