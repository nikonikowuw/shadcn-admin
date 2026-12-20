package storage

import (
	"strings"
	"time"

	"tianshu/server/internal/platform/config"
	platformstorage "tianshu/server/internal/platform/storage"
)

// Supported file categories stored in stored_files.category.
const (
	CategoryAvatar     = "avatar"
	CategoryBranding   = "branding"
	CategoryImport     = "import"
	CategoryExport     = "export"
	CategoryAttachment = "attachment"
)

// Supported file visibility modes stored in stored_files.visibility.
const (
	VisibilityPrivate       = "private"
	VisibilityAuthenticated = "authenticated"
)

// RBAC permission codes enforced by the storage module.
const (
	PermReadAll     = "file:read_all"
	PermDownloadAll = "file:download_all"
	PermManage      = "file:manage"
)

// CategoryPolicy defines size, MIME magic-byte allowlist, and default lifecycle
// rules for a logical upload category.
type CategoryPolicy struct {
	MaxBytes          int64
	AllowedMIMEs      map[string]struct{}
	DefaultVisibility string // Uploaders cannot override the category's access boundary.
	DefaultTTL        time.Duration
}

// BuildPolicies derives per-category upload policies from StorageConfig.
func BuildPolicies(cfg *config.StorageConfig) map[string]CategoryPolicy {
	maxUpload := cfg.MaxUploadBytes
	if maxUpload <= 0 {
		maxUpload = 20 << 20
	}
	maxAvatar := cfg.MaxAvatarBytes
	if maxAvatar <= 0 {
		maxAvatar = 2 << 20
	}
	exportTTL := cfg.DefaultExportTTL
	if exportTTL <= 0 {
		exportTTL = 7 * 24 * time.Hour
	}

	return map[string]CategoryPolicy{
		CategoryAvatar: {
			MaxBytes: maxAvatar,
			AllowedMIMEs: platformstorage.NewMIMEAllowlist(
				"image/jpeg",
				"image/png",
				"image/gif",
				"image/webp",
			),
			DefaultVisibility: VisibilityAuthenticated,
		},
		CategoryBranding: {
			MaxBytes: maxAvatar,
			AllowedMIMEs: platformstorage.NewMIMEAllowlist(
				"image/jpeg",
				"image/png",
				"image/gif",
				"image/webp",
			),
			DefaultVisibility: VisibilityAuthenticated,
		},
		CategoryImport: {
			MaxBytes: maxUpload,
			AllowedMIMEs: platformstorage.NewMIMEAllowlist(
				"text/csv",
				"application/json",
				"text/plain",
				"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
			),
			DefaultVisibility: VisibilityPrivate,
		},
		CategoryExport: {
			MaxBytes: maxUpload,
			AllowedMIMEs: platformstorage.NewMIMEAllowlist(
				"text/csv",
				"application/json",
				"text/plain",
				"application/pdf",
				"application/zip",
				"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
			),
			DefaultVisibility: VisibilityPrivate,
			DefaultTTL:        exportTTL,
		},
		CategoryAttachment: {
			MaxBytes: maxUpload,
			AllowedMIMEs: platformstorage.NewMIMEAllowlist(
				"image/jpeg",
				"image/png",
				"image/gif",
				"image/webp",
				"application/pdf",
				"application/zip",
				"application/vnd.openxmlformats-officedocument.wordprocessingml.document",
				"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
				"application/vnd.openxmlformats-officedocument.presentationml.presentation",
				"text/csv",
				"text/plain",
				"application/json",
			),
			DefaultVisibility: VisibilityPrivate,
		},
	}
}

func normalizeCategory(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}
