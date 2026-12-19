package storage

import (
	"io"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/storage/internal/storagedb"
)

// FileDTO is the public metadata representation returned by file endpoints.
type FileDTO struct {
	ID            uuid.UUID  `json:"id"`
	StorageDriver string     `json:"storage_driver"`
	Category      string     `json:"category"`
	OriginalName  string     `json:"original_name"`
	Ext           string     `json:"ext"`
	MIMEType      string     `json:"mime_type"`
	SizeBytes     int64      `json:"size_bytes"`
	SHA256        string     `json:"sha256"`
	Visibility    string     `json:"visibility"`
	BizType       string     `json:"biz_type,omitempty"`
	BizID         string     `json:"biz_id,omitempty"`
	UploadedBy    *uuid.UUID `json:"uploaded_by,omitempty"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	Expired       bool       `json:"expired"`
	DownloadURL   string     `json:"download_url"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// ListQuery binds and validates GET /api/v1/files query parameters.
type ListQuery struct {
	Scope     string `form:"scope" validate:"omitempty,oneof=mine all"`
	Category  string `form:"category" validate:"omitempty,oneof=avatar import export attachment"`
	Search    string `form:"search" validate:"omitempty,max=100"`
	Page      int    `form:"page" validate:"omitempty,min=1,max=10000"`
	PageSize  int    `form:"page_size" validate:"omitempty,min=1,max=100"`
	SortBy    string `form:"sort_by" validate:"omitempty,oneof=created_at size_bytes original_name"`
	SortOrder string `form:"sort_order" validate:"omitempty,oneof=asc desc"`
}

// PaginationMeta summarizes offset pagination counts for list endpoints.
type PaginationMeta struct {
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

// ListResponse is the paginated file listing payload.
type ListResponse struct {
	Items      []FileDTO      `json:"items"`
	Pagination PaginationMeta `json:"pagination"`
}

// BatchDeleteRequest validates POST /api/v1/files/batch-delete.
type BatchDeleteRequest struct {
	IDs []uuid.UUID `json:"ids" validate:"required,min=1,max=100,dive,required"`
}

// BatchResultResponse reports how many rows a batch operation mutated.
type BatchResultResponse struct {
	Affected int64 `json:"affected"`
}

// UploadParams specifies validated metadata for storing an uploaded file.
type UploadParams struct {
	Category     string
	OriginalName string
	BizType      string
	BizID        string
	UploadedBy   *uuid.UUID
	ExpiresAt    *time.Time
}

// DownloadResult carries an open object stream plus safe HTTP response headers.
type DownloadResult struct {
	File   FileDTO
	Reader io.ReadCloser
	Inline bool
}

// DownloadPath returns the authenticated API download path for a file ID.
func DownloadPath(id uuid.UUID) string {
	return "/api/v1/files/" + id.String() + "/download"
}

// InlinePath returns the authenticated inline preview path for safe image files.
func InlinePath(id uuid.UUID) string {
	return DownloadPath(id) + "?inline=1"
}

func toFileDTO(row *storagedb.StoredFile, now time.Time) FileDTO {
	var expiresAt *time.Time
	expired := false
	if row.ExpiresAt != nil {
		t := row.ExpiresAt.UTC()
		expiresAt = &t
		expired = !t.After(now)
	}
	return FileDTO{
		ID:            row.ID,
		StorageDriver: row.StorageDriver,
		Category:      row.Category,
		OriginalName:  row.OriginalName,
		Ext:           row.Ext,
		MIMEType:      row.MimeType,
		SizeBytes:     row.SizeBytes,
		SHA256:        row.Sha256,
		Visibility:    row.Visibility,
		BizType:       row.BizType,
		BizID:         row.BizID,
		UploadedBy:    row.UploadedBy,
		ExpiresAt:     expiresAt,
		Expired:       expired,
		DownloadURL:   DownloadPath(row.ID),
		CreatedAt:     row.CreatedAt.UTC(),
		UpdatedAt:     row.UpdatedAt.UTC(),
	}
}
