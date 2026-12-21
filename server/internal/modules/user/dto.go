package user

import (
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/user/internal/userdb"
)

// DTO represents a user in API responses.
// Role is the highest-priority active role code (legacy single-role field);
// RoleCodes lists every active role assigned to the user in priority order.
type DTO struct {
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role"`
	RoleCodes   []string  `json:"role_codes"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ListQuery binds and validates user list query parameters.
type ListQuery struct {
	Search   string `form:"search" validate:"omitempty,max=100"`
	Status   string `form:"status" validate:"omitempty,oneof=active disabled"`
	Sort     string `form:"sort" validate:"omitempty,oneof=created_at email"`
	Order    string `form:"order" validate:"omitempty,oneof=asc desc"`
	Page     int    `form:"page" validate:"omitempty,min=1,max=10000"`
	PageSize int    `form:"page_size" validate:"omitempty,min=1,max=100"`
}

// PaginationMeta summarizes offset pagination counts for list endpoints.
type PaginationMeta struct {
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

// ListResponse is the paginated user list payload.
type ListResponse struct {
	Items      []DTO          `json:"items"`
	Pagination PaginationMeta `json:"pagination"`
}

// RoleIDsResponse wraps a user's assigned role IDs in a named JSON object.
type RoleIDsResponse struct {
	RoleIDs []uuid.UUID `json:"role_ids"`
}

// CreateRequest is the payload for creating a user.
type CreateRequest struct {
	Email       string `json:"email" validate:"required,email,max=255"`
	Password    string `json:"password" validate:"required,min=8,max=72"`
	DisplayName string `json:"display_name" validate:"required,min=1,max=100"`
	Status      string `json:"status" validate:"omitempty,oneof=active disabled"`
}

// UpdateRequest is the payload for updating a user.
// DisplayName is optional so status-only PATCH requests do not overwrite concurrent renames.
type UpdateRequest struct {
	DisplayName *string `json:"display_name" validate:"omitempty,min=1,max=100"`
	Status      string  `json:"status" validate:"required,oneof=active disabled"`
}

// ResetPasswordRequest is the payload for an administrator resetting a user's password.
type ResetPasswordRequest struct {
	NewPassword string `json:"new_password" validate:"required,min=8,max=72"`
}

// SetRolesRequest is the payload for replacing a user's roles.
type SetRolesRequest struct {
	RoleIDs []uuid.UUID `json:"role_ids" validate:"required"`
}

func toCreateDTO(u *userdb.CreateUserRow) DTO {
	return DTO{
		ID:          u.ID,
		Email:       u.Email,
		DisplayName: u.DisplayName,
		Role:        "user",
		RoleCodes:   []string{},
		Status:      u.Status,
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
}

func toUpdateDTO(u *userdb.UpdateUserRow) DTO {
	roleCodes := u.RoleCodes
	if roleCodes == nil {
		roleCodes = []string{}
	}
	return DTO{
		ID:          u.ID,
		Email:       u.Email,
		DisplayName: u.DisplayName,
		Role:        u.Role,
		RoleCodes:   roleCodes,
		Status:      u.Status,
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
}
