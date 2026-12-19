package role

import (
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/role/internal/roledb"
)

// DTO represents a role in API responses.
type DTO struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsSystem    bool      `json:"is_system"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ListResponse wraps the list of roles in a named JSON object.
type ListResponse struct {
	Items []DTO `json:"items"`
}

// PermissionIDsResponse wraps a role's assigned permission IDs in a named JSON object.
type PermissionIDsResponse struct {
	PermissionIDs []uuid.UUID `json:"permission_ids"`
}

// CreateRequest is the payload for creating a role.
type CreateRequest struct {
	Code        string `json:"code" validate:"required,min=2,max=50"`
	Name        string `json:"name" validate:"required,min=1,max=100"`
	Description string `json:"description" validate:"max=255"`
	Status      string `json:"status" validate:"omitempty,oneof=active disabled"`
}

// UpdateRequest is the payload for updating a role.
type UpdateRequest struct {
	Name        string `json:"name" validate:"required,min=1,max=100"`
	Description string `json:"description" validate:"max=255"`
	Status      string `json:"status" validate:"required,oneof=active disabled"`
}

// SetPermissionsRequest is the payload for replacing a role's permissions.
type SetPermissionsRequest struct {
	PermissionIDs []uuid.UUID `json:"permission_ids" validate:"required,max=500,dive,required"`
}

func toDTO(r *roledb.Role) DTO {
	return DTO{
		ID:          r.ID,
		Code:        r.Code,
		Name:        r.Name,
		Description: r.Description,
		IsSystem:    r.IsSystem,
		Status:      r.Status,
		CreatedAt:   r.CreatedAt.UTC(),
		UpdatedAt:   r.UpdatedAt.UTC(),
	}
}
