package permission

import (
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
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// Node represents a permission item with nested children.
type Node struct {
	DTO
	Children []*Node `json:"children"`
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

// UpdateRequest is the payload for updating a permission node.
type UpdateRequest struct {
	ParentID  *uuid.UUID `json:"parent_id"`
	Name      string     `json:"name" validate:"required,min=1,max=100"`
	Type      string     `json:"type" validate:"required,oneof=menu button api"`
	Path      string     `json:"path" validate:"max=255"`
	Icon      string     `json:"icon" validate:"max=100"`
	SortOrder int32      `json:"sort_order"`
	Status    string     `json:"status" validate:"required,oneof=active disabled"`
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
		CreatedAt: p.CreatedAt.UTC(),
		UpdatedAt: p.UpdatedAt.UTC(),
	}
}
