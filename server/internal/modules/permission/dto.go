package permission

import (
	"bytes"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/permission/internal/permissiondb"
)

// DTO represents a permission node in API responses.
type DTO struct {
	ID        uuid.UUID  `json:"id"`
	ParentID  *uuid.UUID `json:"parent_id"`
	Code      string     `json:"code"`
	Name      string     `json:"name"`
	Type      string     `json:"type"`
	Path      string     `json:"path"`
	Icon      string     `json:"icon"`
	SortOrder int32      `json:"sort_order"`
	Status    string     `json:"status"`
	IsSystem  bool       `json:"is_system"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// Node represents a permission item with nested children.
type Node struct {
	DTO
	Children []*Node `json:"children"`
}

// TreeResponse wraps the permission tree in a named JSON object.
type TreeResponse struct {
	Items []*Node `json:"items"`
}

// OptionalUUID records whether the parent_id field was present in a JSON payload so an
// explicit null (promote to root) can be distinguished from an omitted field (leave unchanged).
type OptionalUUID struct {
	Set   bool
	Value *uuid.UUID
}

// UnmarshalJSON marks the field as present and accepts either null or a UUID string.
func (o *OptionalUUID) UnmarshalJSON(data []byte) error {
	o.Set = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		o.Value = nil
		return nil
	}
	var id uuid.UUID
	if err := json.Unmarshal(data, &id); err != nil {
		return err
	}
	o.Value = &id
	return nil
}

// CreateRequest is the payload for creating a permission node.
type CreateRequest struct {
	ParentID  *uuid.UUID `json:"parent_id"`
	Code      string     `json:"code" validate:"required,min=2,max=100"`
	Name      string     `json:"name" validate:"required,min=1,max=100"`
	Type      string     `json:"type" validate:"required,oneof=menu button api"`
	Path      string     `json:"path" validate:"max=255"`
	Icon      string     `json:"icon" validate:"max=100"`
	SortOrder int32      `json:"sort_order"`
	Status    string     `json:"status" validate:"omitempty,oneof=active disabled"`
}

// UpdateRequest is a partial PATCH payload: omitted fields keep their current values,
// while an explicit "parent_id": null promotes the node to a root permission.
type UpdateRequest struct {
	ParentID  OptionalUUID `json:"parent_id"`
	Name      *string      `json:"name" validate:"omitempty,min=1,max=100"`
	Type      *string      `json:"type" validate:"omitempty,oneof=menu button api"`
	Path      *string      `json:"path" validate:"omitempty,max=255"`
	Icon      *string      `json:"icon" validate:"omitempty,max=100"`
	SortOrder *int32       `json:"sort_order"`
	Status    *string      `json:"status" validate:"omitempty,oneof=active disabled"`
}

func toDTO(p *permissiondb.Permission) DTO {
	return DTO{
		ID:        p.ID,
		ParentID:  p.ParentID,
		Code:      p.Code,
		Name:      p.Name,
		Type:      p.Type,
		Path:      p.Path,
		Icon:      p.Icon,
		SortOrder: p.SortOrder,
		Status:    p.Status,
		IsSystem:  p.IsSystem,
		CreatedAt: p.CreatedAt.UTC(),
		UpdatedAt: p.UpdatedAt.UTC(),
	}
}
