package auditlog

import (
	"net/http"

	"tianshu/server/internal/platform/apperr"
)

// Audit log module semantic error codes.
const (
	CodeOperationLogNotFound = "AUDIT_OPERATION_LOG_NOT_FOUND"
	CodeLoginLogNotFound     = "AUDIT_LOGIN_LOG_NOT_FOUND"
	CodeExportTooLarge       = "AUDIT_EXPORT_TOO_LARGE"
)

func errOperationLogNotFound() *apperr.AppError {
	return apperr.NotFound(CodeOperationLogNotFound, "operation log was not found")
}

func errLoginLogNotFound() *apperr.AppError {
	return apperr.NotFound(CodeLoginLogNotFound, "login log was not found")
}

func errExportTooLarge() *apperr.AppError {
	return apperr.New(http.StatusRequestEntityTooLarge, CodeExportTooLarge, "audit log export exceeds the maximum file size")
}
