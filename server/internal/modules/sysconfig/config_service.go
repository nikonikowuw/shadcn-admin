package sysconfig

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/sysconfig/internal/sysconfigdb"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/security"
)

var (
	configKeyPattern    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{1,99}$`)
	strictNumberPattern = regexp.MustCompile(`^-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?$`)
)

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

// PolicyIntRange returns the enforced inclusive [minVal, maxVal] bounds for a known
// integer policy key so runtime readers share a single source of truth with write validation.
func PolicyIntRange(key string) (minVal, maxVal int64, ok bool) {
	rule, exists := knownIntRangeRules[keyTrimLower(key)]
	if !exists {
		return 0, 0, false
	}
	return rule.min, rule.max, true
}

// ListConfigs returns parameters matching optional filters.
func (s *Service) ListConfigs(ctx context.Context, group, search string) ([]ConfigDTO, error) {
	return s.repo.ListConfigs(ctx, keyTrimLower(group), strings.TrimSpace(search))
}

// ListConfigGroups returns all distinct parameter group names.
func (s *Service) ListConfigGroups(ctx context.Context) ([]string, error) {
	return s.repo.ListConfigGroups(ctx)
}

// CreateConfig validates and creates a new dynamic parameter.
func (s *Service) CreateConfig(ctx context.Context, req *CreateConfigRequest) (ConfigDTO, error) {
	key := strings.TrimSpace(req.Key)
	if !configKeyPattern.MatchString(key) {
		return ConfigDTO{}, apperr.ValidationFailed([]apperr.FieldDetail{{Field: "key", Tag: "pattern"}})
	}
	normKey := strings.ToLower(key)
	if isManagedLogoKey(normKey) {
		return ConfigDTO{}, errConfigSystemImmutable()
	}
	if req.IsPublic && isPublicExposureForbidden(key) {
		return ConfigDTO{}, errConfigSensitivePublic()
	}
	valueType := keyTrimLower(req.ValueType)
	normalizedValue, err := normalizeAndValidateValue(valueType, req.Value)
	if err != nil {
		return ConfigDTO{}, err
	}
	normalizedValue, domainErr := validateKnownConfigValue(key, valueType, normalizedValue)
	if domainErr != nil {
		return ConfigDTO{}, domainErr
	}
	group := keyTrimLower(req.GroupName)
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
			IsSystem:    isKnownPolicyKey(normKey),
		})
		if createErr != nil {
			if apperr.HasCode(createErr, apperr.CodeConflict) {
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
// Omitted pointer fields (Description, IsPublic) preserve their existing values.
func (s *Service) UpdateConfig(ctx context.Context, id uuid.UUID, req *UpdateConfigRequest) (ConfigDTO, error) {
	var updated ConfigDTO
	if txErr := s.withConfigLock(ctx, func(store Store) error {
		existing, err := store.GetConfigByID(ctx, id)
		if err != nil {
			if apperr.HasCode(err, apperr.CodeNotFound) {
				return errConfigNotFound()
			}
			return err
		}

		if isManagedLogoKey(keyTrimLower(existing.Key)) {
			return errConfigSystemImmutable()
		}
		isPublic := existing.IsPublic
		if req.IsPublic != nil {
			isPublic = *req.IsPublic
		}
		if req.IsPublic != nil && isPublic && isPublicExposureForbidden(existing.Key) {
			return errConfigSensitivePublic()
		}

		valueType := keyTrimLower(req.ValueType)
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
		group := keyTrimLower(req.GroupName)
		if group == "" {
			group = existing.GroupName
		}
		desc := existing.Description
		if req.Description != nil {
			desc = strings.TrimSpace(*req.Description)
		}

		row, err := store.UpdateConfig(ctx, &sysconfigdb.UpdateConfigParams{
			ID:          id,
			ConfigValue: normalizedValue,
			ValueType:   valueType,
			GroupName:   group,
			Description: desc,
			IsPublic:    isPublic,
		})
		if err != nil {
			if apperr.HasCode(err, apperr.CodeNotFound) {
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
		valueType := keyTrimLower(raw.ValueType)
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
			groupName:       keyTrimLower(raw.GroupName),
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
			case apperr.HasCode(getErr, apperr.CodeNotFound):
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
					if apperr.HasCode(createErr, apperr.CodeConflict) {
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
		if apperr.HasCode(err, apperr.CodeNotFound) {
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

func validateKnownConfigValue(key, valueType, normalizedValue string) (string, error) {
	normKey := keyTrimLower(key)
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

// validateConfigCrossFields enforces relational invariants across paired runtime policy parameters.
func validateConfigCrossFields(ctx context.Context, store Store, key, normalizedValue string) error {
	normKey := keyTrimLower(key)
	val, err := strconv.ParseInt(normalizedValue, 10, 64)
	if err != nil {
		// Non-integer keys have no cross-field numeric constraints to verify.
		return nil //nolint:nilerr // intentional skip for non-integer config values
	}

	readPeerInt64 := func(peerKey string) (int64, bool, error) {
		item, getErr := store.GetConfigByKey(ctx, peerKey)
		if getErr != nil {
			if apperr.HasCode(getErr, apperr.CodeNotFound) {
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
