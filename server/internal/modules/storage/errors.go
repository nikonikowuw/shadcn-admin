package storage

import (
	"net/http"

	"tianshu/server/internal/platform/apperr"
)

// Domain-specific error codes owned by the storage module.
const (
	CodeFileNotFound         = "FILE_NOT_FOUND"
	CodeFileForbidden        = "FILE_FORBIDDEN"
	CodeFileExpired          = "FILE_EXPIRED"
	CodeFileTooLarge         = "FILE_TOO_LARGE"
	CodeFileInvalidCategory  = "FILE_INVALID_CATEGORY"
	CodeFileInvalidType      = "FILE_INVALID_TYPE"
	CodeFileEmpty            = "FILE_EMPTY"
	CodeFileMissing          = "FILE_MISSING"
	CodeFileInvalidMultipart = "FILE_INVALID_MULTIPART"
	CodeFileInvalidVis       = "FILE_INVALID_VISIBILITY"
)

func errFileNotFound() *apperr.AppError {
	return apperr.NotFound(CodeFileNotFound, "file not found")
}

func errFileForbidden() *apperr.AppError {
	return apperr.Forbidden(CodeFileForbidden, "you do not have permission to access this file")
}

func errFileExpired() *apperr.AppError {
	return apperr.New(http.StatusGone, CodeFileExpired, "file has expired")
}

func errFileTooLarge() *apperr.AppError {
	return apperr.New(http.StatusRequestEntityTooLarge, CodeFileTooLarge, "file exceeds maximum allowed size")
}

func errFileInvalidCategory() *apperr.AppError {
	return apperr.BadRequest(CodeFileInvalidCategory, "invalid file category")
}

func errFileInvalidType(detected string) *apperr.AppError {
	msg := "file type is not allowed"
	if detected != "" {
		msg = "file type is not allowed: " + detected
	}
	return apperr.New(http.StatusUnsupportedMediaType, CodeFileInvalidType, msg)
}

func errFileEmpty() *apperr.AppError {
	return apperr.BadRequest(CodeFileEmpty, "uploaded file is empty")
}

func errFileMissing() *apperr.AppError {
	return apperr.BadRequest(CodeFileMissing, "multipart file field is required")
}

func errFileInvalidMultipart(err error) *apperr.AppError {
	return apperr.BadRequest(CodeFileInvalidMultipart, "invalid multipart upload payload").WithCause(err)
}

func errFileInvalidVisibility() *apperr.AppError {
	return apperr.BadRequest(CodeFileInvalidVis, "invalid file visibility")
}
