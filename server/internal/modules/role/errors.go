package role

import (
	"errors"

	"tianshu/server/internal/platform/apperr"
)

// Role module semantic error codes.
const (
	CodeNotFound            = "ROLE_NOT_FOUND"
	CodeAlreadyExists       = "ROLE_ALREADY_EXISTS"
	CodeSystemImmutable     = "ROLE_SYSTEM_IMMUTABLE"
	CodePermissionNotFound  = "ROLE_PERMISSION_NOT_FOUND"
	CodePrivilegeEscalation = "ROLE_PRIVILEGE_ESCALATION"
)

// Allowed role statuses.
const (
	StatusActive   = "active"
	StatusDisabled = "disabled"
)

func errNotFound() *apperr.AppError {
	return apperr.NotFound(CodeNotFound, "role was not found")
}

func errAlreadyExists() *apperr.AppError {
	return apperr.Conflict(CodeAlreadyExists, "role code already exists")
}

func errSystemImmutable() *apperr.AppError {
	return apperr.Forbidden(CodeSystemImmutable, "system role cannot be deleted, disabled, or have its permissions modified")
}

func errPermissionNotFound() *apperr.AppError {
	return apperr.BadRequest(CodePermissionNotFound, "one or more referenced permissions were not found")
}

func errPrivilegeEscalation() *apperr.AppError {
	return apperr.Forbidden(CodePrivilegeEscalation, "cannot assign permissions that you do not hold")
}

func isAppErrCode(err error, code string) bool {
	var appErr *apperr.AppError
	return errors.As(err, &appErr) && appErr.Code == code
}
