package auditlog

import (
	"time"

	"github.com/google/uuid"
)

// OperationLogDTO represents a persisted administrative write operation record.
type OperationLogDTO struct {
	ID           uuid.UUID  `json:"id"`
	RequestID    string     `json:"request_id"`
	UserID       *uuid.UUID `json:"user_id"`
	UserRole     string     `json:"user_role"`
	ActorEmail   string     `json:"actor_email"`
	Module       string     `json:"module"`
	Action       string     `json:"action"`
	Method       string     `json:"method"`
	Path         string     `json:"path"`
	Query        string     `json:"query"`
	StatusCode   int32      `json:"status_code"`
	LatencyMs    int64      `json:"latency_ms"`
	ClientIP     string     `json:"client_ip"`
	UserAgent    string     `json:"user_agent"`
	RequestBody  string     `json:"request_body"`
	ErrorMessage string     `json:"error_message"`
	CreatedAt    time.Time  `json:"created_at"`
}

// PaginationMeta summarizes offset pagination counts for list endpoints.
type PaginationMeta struct {
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

// OperationLogListResponse is the paginated response for operation logs.
type OperationLogListResponse struct {
	Items      []OperationLogDTO `json:"items"`
	Pagination PaginationMeta    `json:"pagination"`
}

// OperationLogQuery binds and validates query parameters for listing operation logs.
type OperationLogQuery struct {
	Search    string `form:"search" validate:"omitempty,max=100"`
	Module    string `form:"module" validate:"omitempty,max=64"`
	Method    string `form:"method" validate:"omitempty,oneof=GET POST PUT PATCH DELETE get post put patch delete"`
	Status    string `form:"status" validate:"omitempty,oneof=success failed SUCCESS FAILED"`
	StartAt   string `form:"start_at" validate:"omitempty,max=64"`
	EndAt     string `form:"end_at" validate:"omitempty,max=64"`
	SortBy    string `form:"sort_by" validate:"omitempty,oneof=created_at latency_ms"`
	SortOrder string `form:"sort_order" validate:"omitempty,oneof=asc desc"`
	Page      int    `form:"page" validate:"omitempty,min=1,max=10000"`
	Limit     int    `form:"limit" validate:"omitempty,min=1,max=100"`
}

// OperationLogFilter defines query filters for listing operation logs.
type OperationLogFilter struct {
	Search    string
	Module    string
	Method    string
	Status    string // "success" (<400) or "failed" (>=400)
	StartAt   *time.Time
	EndAt     *time.Time
	SortBy    string
	SortOrder string
	Page      int
	Limit     int
}

// LoginLogDTO represents a persisted authentication event record.
type LoginLogDTO struct {
	ID         uuid.UUID  `json:"id"`
	RequestID  string     `json:"request_id"`
	UserID     *uuid.UUID `json:"user_id"`
	Email      string     `json:"email"`
	Event      string     `json:"event"`
	Status     string     `json:"status"`
	ClientIP   string     `json:"client_ip"`
	UserAgent  string     `json:"user_agent"`
	FailReason string     `json:"fail_reason"`
	CreatedAt  time.Time  `json:"created_at"`
}

// LoginLogListResponse is the paginated response for login logs.
type LoginLogListResponse struct {
	Items      []LoginLogDTO  `json:"items"`
	Pagination PaginationMeta `json:"pagination"`
}

// LoginLogQuery binds and validates query parameters for listing login logs.
type LoginLogQuery struct {
	Search    string `form:"search" validate:"omitempty,max=100"`
	Event     string `form:"event" validate:"omitempty,oneof=login logout register setup refresh_failed LOGIN LOGOUT REGISTER SETUP REFRESH_FAILED"`
	Status    string `form:"status" validate:"omitempty,oneof=success failed SUCCESS FAILED"`
	StartAt   string `form:"start_at" validate:"omitempty,max=64"`
	EndAt     string `form:"end_at" validate:"omitempty,max=64"`
	SortBy    string `form:"sort_by" validate:"omitempty,oneof=created_at"`
	SortOrder string `form:"sort_order" validate:"omitempty,oneof=asc desc"`
	Page      int    `form:"page" validate:"omitempty,min=1,max=10000"`
	Limit     int    `form:"limit" validate:"omitempty,min=1,max=100"`
}

// LoginLogFilter defines query filters for listing login logs.
type LoginLogFilter struct {
	Search    string
	Event     string
	Status    string // "success" or "failed"
	StartAt   *time.Time
	EndAt     *time.Time
	SortBy    string
	SortOrder string
	Page      int
	Limit     int
}
