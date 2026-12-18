package user

import (
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/user/internal/userdb"
)

// DTO represents a user in API responses.
type DTO struct {
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ListResponse is the paginated user list payload.
type ListResponse struct {
	Items []DTO `json:"items"`
	Total int64 `json:"total"`
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
}

// CreateRequest is the payload for creating a user.
type CreateRequest struct {
	Email       string `json:"email" validate:"required,email,max=255"`
	Password    string `json:"password" validate:"required,min=8,max=72"`
	DisplayName string `json:"display_name" validate:"required,min=1,max=100"`
	Status      string `json:"status" validate:"omitempty,oneof=active disabled"`
}

// UpdateRequest is the payload for updating a user.
type UpdateRequest struct {
	DisplayName string `json:"display_name" validate:"required,min=1,max=100"`
	Status      string `json:"status" validate:"required,oneof=active disabled"`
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
		Role:        u.Role,
		Status:      u.Status,
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
}

func toUpdateDTO(u *userdb.UpdateUserRow) DTO {
	return DTO{
		ID:          u.ID,
		Email:       u.Email,
		DisplayName: u.DisplayName,
		Role:        u.Role,
		Status:      u.Status,
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
}
