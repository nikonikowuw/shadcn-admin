// Package sysconfig manages dynamic key-value system parameters and reusable enum dictionaries.
package sysconfig

import (
	"time"

	"github.com/google/uuid"
)

// Managed branding configuration keys.
const (
	KeySiteName          = "site.name"
	KeySiteLogoFileID    = "site.logo_file_id"
	PublicKeySiteLogoURL = "site.logo_url"
)

// SiteLogoResponse reports the active public URL for the dynamic site logo
// (empty string when the built-in default logo is active).
type SiteLogoResponse struct {
	LogoURL string `json:"logo_url"`
}

// SiteLogoPublicPath returns the cache-busted public endpoint for a stored logo file ID.
func SiteLogoPublicPath(fileID uuid.UUID) string {
	return "/api/v1/configs/public/logo?v=" + fileID.String()
}

// ConfigDTO represents a dynamic system parameter record.
type ConfigDTO struct {
	ID          uuid.UUID `json:"id"`
	Key         string    `json:"key"`
	Value       string    `json:"value"`
	ValueType   string    `json:"value_type"`
	GroupName   string    `json:"group_name"`
	Description string    `json:"description"`
	IsPublic    bool      `json:"is_public"`
	IsSystem    bool      `json:"is_system"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// PublicConfigDTO exposes only safe, public-marked parameters to unauthenticated clients.
type PublicConfigDTO struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	ValueType string `json:"value_type"`
}

// ConfigListResponse wraps system parameters in a named JSON object.
type ConfigListResponse struct {
	Items []ConfigDTO `json:"items"`
}

// PublicConfigListResponse wraps public system parameters in a named JSON object.
type PublicConfigListResponse struct {
	Items []PublicConfigDTO `json:"items"`
}

// ConfigGroupListResponse wraps distinct config group names in a named JSON object.
type ConfigGroupListResponse struct {
	Items []string `json:"items"`
}

// DictTypeListResponse wraps dictionary types in a named JSON object.
type DictTypeListResponse struct {
	Items []DictTypeDTO `json:"items"`
}

// DictItemListResponse wraps dictionary items in a named JSON object.
type DictItemListResponse struct {
	Items []DictItemDTO `json:"items"`
}

// DictLookupItemListResponse wraps active lookup dictionary items in a named JSON object.
type DictLookupItemListResponse struct {
	Items []DictLookupItemDTO `json:"items"`
}

// ListConfigsQuery filters system parameters.
type ListConfigsQuery struct {
	Group  string `form:"group" validate:"omitempty,max=64"`
	Search string `form:"search" validate:"omitempty,max=100"`
}

// CreateConfigRequest creates a new dynamic system parameter.
type CreateConfigRequest struct {
	Key         string `json:"key" validate:"required,min=2,max=100"`
	Value       string `json:"value" validate:"max=4096"`
	ValueType   string `json:"value_type" validate:"required,oneof=string number boolean json"`
	GroupName   string `json:"group_name" validate:"omitempty,max=64"`
	Description string `json:"description" validate:"omitempty,max=255"`
	IsPublic    bool   `json:"is_public"`
}

// UpdateConfigRequest updates an existing dynamic system parameter.
// Optional pointer fields preserve existing values when omitted from PATCH payloads.
type UpdateConfigRequest struct {
	Value       string  `json:"value" validate:"max=4096"`
	ValueType   string  `json:"value_type" validate:"required,oneof=string number boolean json"`
	GroupName   string  `json:"group_name" validate:"omitempty,max=64"`
	Description *string `json:"description,omitempty" validate:"omitempty,max=255"`
	IsPublic    *bool   `json:"is_public,omitempty"`
}

// BatchUpsertConfigItem represents a single parameter updated in an atomic policy batch save.
type BatchUpsertConfigItem struct {
	Key         string `json:"key" validate:"required,min=2,max=100"`
	Value       string `json:"value" validate:"max=4096"`
	ValueType   string `json:"value_type" validate:"required,oneof=string number boolean json"`
	GroupName   string `json:"group_name" validate:"omitempty,max=64"`
	Description string `json:"description" validate:"omitempty,max=255"`
	IsPublic    *bool  `json:"is_public,omitempty"`
}

// BatchUpsertConfigsRequest atomically updates existing parameters or initializes known policy keys.
type BatchUpsertConfigsRequest struct {
	Items []BatchUpsertConfigItem `json:"items" validate:"required,min=1,max=50,dive"`
}

// DictTypeDTO represents a dictionary category with its item count.
type DictTypeDTO struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsSystem    bool      `json:"is_system"`
	Status      string    `json:"status"`
	ItemCount   int64     `json:"item_count"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ListDictTypesQuery filters dictionary types.
type ListDictTypesQuery struct {
	Search string `form:"search" validate:"omitempty,max=100"`
	Status string `form:"status" validate:"omitempty,oneof=active disabled"`
}

// CreateDictTypeRequest creates a new dictionary type.
type CreateDictTypeRequest struct {
	Code        string `json:"code" validate:"required,min=2,max=64"`
	Name        string `json:"name" validate:"required,max=100"`
	Description string `json:"description" validate:"omitempty,max=255"`
	Status      string `json:"status" validate:"omitempty,oneof=active disabled"`
}

// UpdateDictTypeRequest updates an existing dictionary type.
type UpdateDictTypeRequest struct {
	Name        string `json:"name" validate:"required,max=100"`
	Description string `json:"description" validate:"omitempty,max=255"`
	Status      string `json:"status" validate:"required,oneof=active disabled"`
}

// DictItemDTO represents a single enum option within a dictionary type.
type DictItemDTO struct {
	ID        uuid.UUID `json:"id"`
	TypeID    uuid.UUID `json:"type_id"`
	Label     string    `json:"label"`
	Value     string    `json:"value"`
	Color     string    `json:"color"`
	SortOrder int32     `json:"sort_order"`
	IsSystem  bool      `json:"is_system"`
	Status    string    `json:"status"`
	Remark    string    `json:"remark"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// DictLookupItemDTO exposes only the option fields needed by authenticated UI
// clients to render dropdowns and status badges without leaking admin metadata.
type DictLookupItemDTO struct {
	Label     string `json:"label"`
	Value     string `json:"value"`
	Color     string `json:"color"`
	SortOrder int32  `json:"sort_order"`
	Remark    string `json:"remark"`
}

// CreateDictItemRequest creates a dictionary item under a type.
type CreateDictItemRequest struct {
	Label     string `json:"label" validate:"required,max=100"`
	Value     string `json:"value" validate:"required,max=64"`
	Color     string `json:"color" validate:"omitempty,oneof=slate blue emerald amber rose violet"`
	SortOrder int32  `json:"sort_order"`
	Status    string `json:"status" validate:"omitempty,oneof=active disabled"`
	Remark    string `json:"remark" validate:"omitempty,max=255"`
}

// UpdateDictItemRequest updates an existing dictionary item.
type UpdateDictItemRequest struct {
	Label     string `json:"label" validate:"required,max=100"`
	Value     string `json:"value" validate:"required,max=64"`
	Color     string `json:"color" validate:"omitempty,oneof=slate blue emerald amber rose violet"`
	SortOrder int32  `json:"sort_order"`
	Status    string `json:"status" validate:"required,oneof=active disabled"`
	Remark    string `json:"remark" validate:"omitempty,max=255"`
}
