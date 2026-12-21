package notification

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Notification categories, severities, announcement lifecycle statuses, and permission codes.
const (
	// NotifyChannel is the PostgreSQL LISTEN/NOTIFY channel for real-time notification and announcement updates.
	NotifyChannel = "notifications_events"

	CategoryTask     = "task"
	CategorySecurity = "security"
	CategorySystem   = "system"

	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityCritical = "critical"

	AnnouncementDraft     = "draft"
	AnnouncementPublished = "published"
	AnnouncementArchived  = "archived"

	PermAnnouncementRead   = "announcement:read"
	PermAnnouncementCreate = "announcement:create"
	PermAnnouncementUpdate = "announcement:update"
	PermAnnouncementDelete = "announcement:delete"

	DefaultRetentionDays = 90

	defaultListPageSize = 20
	maxListPage         = 10000
	maxListPageSize     = 100
)

func normalizeListPagination(page, pageSize int) (normalizedPage, normalizedLimit int) {
	if page < 1 {
		page = 1
	} else if page > maxListPage {
		page = maxListPage
	}
	if pageSize < 1 {
		pageSize = defaultListPageSize
	} else if pageSize > maxListPageSize {
		pageSize = maxListPageSize
	}
	return page, pageSize
}

// CreateNotificationParams defines inputs for creating a point-to-point user notification.
type CreateNotificationParams struct {
	UserID    uuid.UUID
	Category  string
	Severity  string
	TitleKey  string
	BodyKey   string
	Params    map[string]any
	ActionURL string
}

// DTO represents a personal notification sent to the frontend inbox.
type DTO struct {
	ID        uuid.UUID       `json:"id"`
	Category  string          `json:"category"`
	Severity  string          `json:"severity"`
	TitleKey  string          `json:"title_key"`
	BodyKey   string          `json:"body_key"`
	Params    json.RawMessage `json:"params"`
	ActionURL string          `json:"action_url"`
	ReadAt    *time.Time      `json:"read_at,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
}

// ListQuery filters GET /api/v1/notifications.
type ListQuery struct {
	Page     int    `form:"page" validate:"omitempty,min=1,max=10000"`
	Limit    int    `form:"limit" validate:"omitempty,min=1,max=100"`
	Category string `form:"category" validate:"omitempty,oneof=task security system"`
	Read     string `form:"read" validate:"omitempty,oneof=all read unread"`
}

// PaginationMeta summarizes offset pagination counts for list endpoints.
type PaginationMeta struct {
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

// ListResponse returns paginated personal notifications.
type ListResponse struct {
	Items      []DTO          `json:"items"`
	Pagination PaginationMeta `json:"pagination"`
}

// UnreadCountResponse summarizes unread personal notifications and active announcements.
type UnreadCountResponse struct {
	Total         int64 `json:"total"`
	Notifications int64 `json:"notifications"`
	Announcements int64 `json:"announcements"`
}

// ActiveAnnouncementDTO represents an active published announcement for the current user.
type ActiveAnnouncementDTO struct {
	ID        uuid.UUID  `json:"id"`
	Title     string     `json:"title"`
	Content   string     `json:"content"`
	Severity  string     `json:"severity"`
	Pinned    bool       `json:"pinned"`
	StartsAt  *time.Time `json:"starts_at,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	IsRead    bool       `json:"is_read"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// ActiveAnnouncementListResponse wraps active announcements in a named JSON object.
type ActiveAnnouncementListResponse struct {
	Items []ActiveAnnouncementDTO `json:"items"`
}

// AnnouncementDTO represents a full announcement row for admin management.
type AnnouncementDTO struct {
	ID        uuid.UUID  `json:"id"`
	Title     string     `json:"title"`
	Content   string     `json:"content"`
	Severity  string     `json:"severity"`
	Status    string     `json:"status"`
	Pinned    bool       `json:"pinned"`
	StartsAt  *time.Time `json:"starts_at,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	CreatedBy *uuid.UUID `json:"created_by,omitempty"`
	UpdatedBy *uuid.UUID `json:"updated_by,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// AnnouncementListQuery filters admin GET /api/v1/announcements.
type AnnouncementListQuery struct {
	Page     int    `form:"page" validate:"omitempty,min=1,max=10000"`
	Limit    int    `form:"limit" validate:"omitempty,min=1,max=100"`
	Status   string `form:"status" validate:"omitempty,oneof=draft published archived"`
	Severity string `form:"severity" validate:"omitempty,oneof=info warning critical"`
	Search   string `form:"search" validate:"omitempty,max=120"`
}

// AnnouncementListResponse returns paginated announcements for administrators.
type AnnouncementListResponse struct {
	Items      []AnnouncementDTO `json:"items"`
	Pagination PaginationMeta    `json:"pagination"`
}

// CreateAnnouncementRequest validates POST /api/v1/announcements.
type CreateAnnouncementRequest struct {
	Title     string     `json:"title" validate:"required,min=1,max=200"`
	Content   string     `json:"content" validate:"required,min=1,max=5000"`
	Severity  string     `json:"severity" validate:"omitempty,oneof=info warning critical"`
	Status    string     `json:"status" validate:"omitempty,oneof=draft published archived"`
	Pinned    bool       `json:"pinned"`
	StartsAt  *time.Time `json:"starts_at"`
	ExpiresAt *time.Time `json:"expires_at"`
}

// UpdateAnnouncementRequest validates PUT /api/v1/announcements/{id}.
type UpdateAnnouncementRequest struct {
	Title     string     `json:"title" validate:"required,min=1,max=200"`
	Content   string     `json:"content" validate:"required,min=1,max=5000"`
	Severity  string     `json:"severity" validate:"required,oneof=info warning critical"`
	Status    string     `json:"status" validate:"required,oneof=draft published archived"`
	Pinned    bool       `json:"pinned"`
	StartsAt  *time.Time `json:"starts_at"`
	ExpiresAt *time.Time `json:"expires_at"`
}

// BatchAnnouncementStatusRequest validates POST /api/v1/announcements/batch-status.
type BatchAnnouncementStatusRequest struct {
	IDs    []uuid.UUID `json:"ids" validate:"required,min=1,max=100"`
	Status string      `json:"status" validate:"required,oneof=draft published archived"`
}

// BatchAnnouncementDeleteRequest validates POST /api/v1/announcements/batch-delete.
type BatchAnnouncementDeleteRequest struct {
	IDs []uuid.UUID `json:"ids" validate:"required,min=1,max=100"`
}

// BatchResultResponse reports how many rows a batch operation mutated.
type BatchResultResponse struct {
	Affected int64 `json:"affected"`
}

// Event is the compact JSON payload broadcast over PostgreSQL LISTEN/NOTIFY and SSE.
type Event struct {
	Kind           string    `json:"kind"` // "notification" or "announcement"
	UserID         uuid.UUID `json:"user_id,omitempty"`
	NotificationID uuid.UUID `json:"notification_id,omitempty"`
	AnnouncementID uuid.UUID `json:"announcement_id,omitempty"`
	Action         string    `json:"action,omitempty"` // "created", "updated", "deleted"
	Notification   *DTO      `json:"notification,omitempty"`
}

// isSafeActionURL ensures notification links stay within the current origin and never use dangerous schemes.
func isSafeActionURL(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return true
	}
	if !strings.HasPrefix(s, "/") || strings.HasPrefix(s, "//") {
		return false
	}
	if strings.ContainsAny(s, "\r\n\t\\") {
		return false
	}
	return true
}
