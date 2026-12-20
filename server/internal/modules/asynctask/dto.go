// Package asynctask provides a River-backed one-shot asynchronous task center
// with PostgreSQL domain tracking, pluggable artifact storage, and LISTEN/NOTIFY SSE updates.
package asynctask

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Task lifecycle statuses persisted in async_tasks.status.
const (
	StatusPending   = "pending"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

// Logical River queue names isolating fast jobs from IO-heavy exports.
const (
	QueueDefault = "default"
	QueueExport  = "export"
)

// RBAC permission codes governing global task visibility and actions.
const (
	PermReadAll     = "async_task:read_all"
	PermManage      = "async_task:manage"
	PermDownloadAll = "async_task:download_all"
)

// NotifyChannel is the PostgreSQL LISTEN/NOTIFY channel for real-time task updates.
const NotifyChannel = "async_tasks_events"

// TaskDTO is the external representation returned by task REST endpoints.
type TaskDTO struct {
	ID                uuid.UUID       `json:"id"`
	TaskType          string          `json:"task_type"`
	QueueName         string          `json:"queue_name"`
	Title             string          `json:"title"`
	Status            string          `json:"status"`
	Progress          int16           `json:"progress"`
	Stage             string          `json:"stage"`
	Params            json.RawMessage `json:"params"`
	Result            json.RawMessage `json:"result,omitempty"`
	ErrorCode         *string         `json:"error_code,omitempty"`
	ErrorMessage      string          `json:"error_message,omitempty"`
	Attempt           int32           `json:"attempt"`
	MaxAttempts       int32           `json:"max_attempts"`
	HasArtifact       bool            `json:"has_artifact"`
	ArtifactName      *string         `json:"artifact_name,omitempty"`
	ArtifactMime      *string         `json:"artifact_mime,omitempty"`
	ArtifactSize      *int64          `json:"artifact_size,omitempty"`
	ArtifactExpiresAt *time.Time      `json:"artifact_expires_at,omitempty"`
	ArtifactExpired   bool            `json:"artifact_expired"`
	CreatedBy         *uuid.UUID      `json:"created_by,omitempty"`
	CancelRequested   bool            `json:"cancel_requested"`
	StartedAt         *time.Time      `json:"started_at,omitempty"`
	FinishedAt        *time.Time      `json:"finished_at,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

// TaskListQuery binds and validates query parameters for GET /api/v1/tasks.
type TaskListQuery struct {
	Scope     string `form:"scope" validate:"omitempty,oneof=mine all"`
	Status    string `form:"status" validate:"omitempty,oneof=pending running succeeded failed cancelled"`
	TaskType  string `form:"task_type" validate:"omitempty,max=100"`
	Search    string `form:"search" validate:"omitempty,max=100"`
	CreatedBy string `form:"created_by" validate:"omitempty,uuid"`
	SortBy    string `form:"sort_by" validate:"omitempty,oneof=created_at"`
	SortOrder string `form:"sort_order" validate:"omitempty,oneof=asc desc"`
	Page      int    `form:"page" validate:"omitempty,min=1,max=10000"`
	Limit     int    `form:"limit" validate:"omitempty,min=1,max=100"`
}

// TaskListFilter defines normalized repository filtering options.
type TaskListFilter struct {
	Status    string
	TaskType  string
	Search    string
	CreatedBy *uuid.UUID
	SortBy    string
	SortOrder string
	Page      int
	Limit     int
}

// PaginationMeta summarizes offset pagination counts for list endpoints.
type PaginationMeta struct {
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

// TaskListResponse is the paginated response returned by GET /api/v1/tasks.
type TaskListResponse struct {
	Items      []TaskDTO      `json:"items"`
	Pagination PaginationMeta `json:"pagination"`
}

// Event is the compact JSON payload broadcast over PostgreSQL NOTIFY and SSE.
// Keeping it small avoids PostgreSQL's 8KB notification limit.
type Event struct {
	ID              uuid.UUID  `json:"id"`
	TaskType        string     `json:"task_type"`
	Status          string     `json:"status"`
	Progress        int16      `json:"progress"`
	Stage           string     `json:"stage"`
	ErrorCode       *string    `json:"error_code,omitempty"`
	ErrorMessage    string     `json:"error_message,omitempty"`
	HasArtifact     bool       `json:"has_artifact"`
	CancelRequested bool       `json:"cancel_requested"`
	CreatedBy       *uuid.UUID `json:"created_by,omitempty"`
	UpdatedAt       time.Time  `json:"updated_at"`
}
