package sysconfig

import (
	"context"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/sysconfig/internal/sysconfigdb"
	"tianshu/server/internal/platform/apperr"
)

var dictCodePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:-]{1,63}$`)

func validateRequiredTrimmed(field, value string) (string, *apperr.FieldDetail) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", &apperr.FieldDetail{Field: field, Tag: "required"}
	}
	return trimmed, nil
}

// ListDictTypes returns dictionary types matching optional filters.
func (s *Service) ListDictTypes(ctx context.Context, search, status string) ([]DictTypeDTO, error) {
	return s.repo.ListDictTypes(ctx, strings.TrimSpace(search), keyTrimLower(status))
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
	name, nameErr := validateRequiredTrimmed("name", req.Name)
	if nameErr != nil {
		return DictTypeDTO{}, apperr.ValidationFailed([]apperr.FieldDetail{*nameErr})
	}
	status := keyTrimLower(req.Status)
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
		Name:        name,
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
	name, nameErr := validateRequiredTrimmed("name", req.Name)
	if nameErr != nil {
		return DictTypeDTO{}, apperr.ValidationFailed([]apperr.FieldDetail{*nameErr})
	}
	existing, err := s.repo.GetDictTypeByID(ctx, id)
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return DictTypeDTO{}, errDictTypeNotFound()
		}
		return DictTypeDTO{}, err
	}
	status := keyTrimLower(req.Status)
	if existing.IsSystem && status != StatusActive {
		return DictTypeDTO{}, errDictTypeSystemImmutable()
	}

	updated, err := s.repo.UpdateDictType(ctx, &sysconfigdb.UpdateDictTypeParams{
		ID:          id,
		Name:        name,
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
	items, err := s.repo.ListDictItemsByType(ctx, dt.ID)
	if err != nil {
		return nil, err
	}
	out := make([]DictLookupItemDTO, 0, len(items))
	for i := range items {
		if items[i].Status != StatusActive {
			continue
		}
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

func validateDictItemFields(rawLabel, rawValue string) (label, value string, err error) {
	var details []apperr.FieldDetail
	var detail *apperr.FieldDetail
	label, detail = validateRequiredTrimmed("label", rawLabel)
	if detail != nil {
		details = append(details, *detail)
	}
	value, detail = validateRequiredTrimmed("value", rawValue)
	if detail != nil {
		details = append(details, *detail)
	}
	if len(details) > 0 {
		return "", "", apperr.ValidationFailed(details)
	}
	return label, value, nil
}

// CreateDictItem creates a dictionary item under the specified type.
func (s *Service) CreateDictItem(ctx context.Context, typeID uuid.UUID, req *CreateDictItemRequest) (DictItemDTO, error) {
	label, value, valErr := validateDictItemFields(req.Label, req.Value)
	if valErr != nil {
		return DictItemDTO{}, valErr
	}
	if _, err := s.repo.GetDictTypeByID(ctx, typeID); err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return DictItemDTO{}, errDictTypeNotFound()
		}
		return DictItemDTO{}, err
	}
	status := keyTrimLower(req.Status)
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
		Label:     label,
		Value:     value,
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
	label, value, valErr := validateDictItemFields(req.Label, req.Value)
	if valErr != nil {
		return DictItemDTO{}, valErr
	}
	existing, err := s.repo.GetDictItemByID(ctx, id)
	if err != nil {
		if isAppErrCode(err, apperr.CodeNotFound) {
			return DictItemDTO{}, errDictItemNotFound()
		}
		return DictItemDTO{}, err
	}
	status := keyTrimLower(req.Status)
	if existing.IsSystem && (value != existing.Value || status != StatusActive) {
		return DictItemDTO{}, errDictItemSystemImmutable()
	}

	updated, err := s.repo.UpdateDictItem(ctx, &sysconfigdb.UpdateDictItemParams{
		ID:        id,
		Label:     label,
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
