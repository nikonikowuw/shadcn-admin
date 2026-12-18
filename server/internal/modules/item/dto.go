package item

import (
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/item/internal/itemdb"
)

// CreateRequest validates item creation input.
type CreateRequest struct {
	Title       string `json:"title" validate:"required,min=1,max=160"`
	Description string `json:"description" validate:"max=4000"`
	Status      string `json:"status" validate:"omitempty,oneof=draft active archived"`
}

// UpdateRequest validates partial item updates (nil fields remain unchanged).
type UpdateRequest struct {
	Title       *string `json:"title" validate:"omitempty,min=1,max=160"`
	Description *string `json:"description" validate:"omitempty,max=4000"`
	Status      *string `json:"status" validate:"omitempty,oneof=draft active archived"`
}

// ListQuery binds and validates dynamic filtering, sorting, and pagination query parameters.
type ListQuery struct {
	Status   string `form:"status" validate:"omitempty,oneof=draft active archived"`
	Keyword  string `form:"keyword" validate:"omitempty,max=100"`
	SortBy   string `form:"sort_by" validate:"omitempty,max=32"`
	SortDir  string `form:"sort_dir" validate:"omitempty,oneof=asc desc ASC DESC"`
	Page     int    `form:"page" validate:"omitempty,min=1,max=10000"`
	PageSize int    `form:"page_size" validate:"omitempty,min=1,max=100"`
}

// Response is the public API representation of an item with UTC timestamps.
type Response struct {
	ID          uuid.UUID `json:"id"`
	OwnerID     uuid.UUID `json:"owner_id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// PaginationMeta summarizes offset pagination counts for list endpoints.
type PaginationMeta struct {
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

// ListResponse is the pure HTTP list container returned by GET /api/v1/items.
type ListResponse struct {
	Items      []Response     `json:"items"`
	Pagination PaginationMeta `json:"pagination"`
}

// BatchDeleteRequest validates a list of item IDs for batch deletion.
type BatchDeleteRequest struct {
	IDs []uuid.UUID `json:"ids" validate:"required,min=1,max=100,dive,required"`
}

// BatchUpdateStatusRequest validates a list of item IDs and target status.
type BatchUpdateStatusRequest struct {
	IDs    []uuid.UUID `json:"ids" validate:"required,min=1,max=100,dive,required"`
	Status string      `json:"status" validate:"required,oneof=draft active archived"`
}

// BatchResultResponse returns the number of affected rows for batch operations.
type BatchResultResponse struct {
	Affected int64 `json:"affected"`
}

func toResponse(row *itemdb.Item) Response {
	return Response{
		ID:          row.ID,
		OwnerID:     row.OwnerID,
		Title:       row.Title,
		Description: row.Description,
		Status:      row.Status,
		CreatedAt:   row.CreatedAt.UTC(),
		UpdatedAt:   row.UpdatedAt.UTC(),
	}
}
