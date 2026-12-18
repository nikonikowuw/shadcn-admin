// Package dashboard serves aggregated system overview metrics for the admin console.
package dashboard

import (
	"time"

	"github.com/google/uuid"
)

// OverviewQuery binds and validates query parameters for GET /api/v1/dashboard/overview.
type OverviewQuery struct {
	Days int    `form:"days" validate:"omitempty,oneof=7 14 30"`
	TZ   string `form:"tz" validate:"omitempty,max=64"`
}

// Scope controls which sections of the overview payload the caller may view.
type Scope struct {
	CanReadUsers     bool
	CanReadAuditLogs bool
}

// UserStats summarizes user account counts by status.
type UserStats struct {
	Total    int64 `json:"total"`
	Active   int64 `json:"active"`
	Disabled int64 `json:"disabled"`
}

// LoginStats summarizes login attempt outcomes for a time window.
type LoginStats struct {
	Total   int64 `json:"total"`
	Success int64 `json:"success"`
	Failed  int64 `json:"failed"`
}

// OperationTrendPoint represents daily operation audit counts in the requested timezone.
type OperationTrendPoint struct {
	Date    string `json:"date"`
	Total   int64  `json:"total"`
	Success int64  `json:"success"`
	Failed  int64  `json:"failed"`
}

// RecentLoginDTO is a compact view of a recent authentication log entry.
type RecentLoginDTO struct {
	ID         uuid.UUID `json:"id"`
	Email      string    `json:"email"`
	Event      string    `json:"event"`
	Status     string    `json:"status"`
	ClientIP   string    `json:"client_ip"`
	FailReason string    `json:"fail_reason"`
	CreatedAt  time.Time `json:"created_at"`
}

// OverviewResponse is the aggregated payload returned by GET /api/v1/dashboard/overview.
// Sections are omitted when the caller lacks the corresponding read permission.
type OverviewResponse struct {
	Days           int                   `json:"days"`
	TimeZone       string                `json:"time_zone"`
	GeneratedAt    time.Time             `json:"generated_at"`
	Users          *UserStats            `json:"users,omitempty"`
	ActiveAPIKeys  *int64                `json:"active_api_keys,omitempty"`
	TodayLogins    *LoginStats           `json:"today_logins,omitempty"`
	OperationTrend []OperationTrendPoint `json:"operation_trend,omitempty"`
	RecentLogins   []RecentLoginDTO      `json:"recent_logins,omitempty"`
}
