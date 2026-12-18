package role

import (
	"errors"

	"tianshu/server/internal/platform/apperr"
)

// Role module semantic error codes.
const (
	CodeNotFound        = "ROLE_NOT_FOUND"
	CodeAlreadyExists   = "ROLE_ALREADY_EXISTS"
	CodeSystemImmutable = "ROLE_SYSTEM_IMMUTABLE"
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
	return apperr.Forbidden(CodeSystemImmutable, "system role cannot be deleted or disabled")
}

func isAppErrCode(err error, code string) bool {
	var appErr *apperr.AppError
	return errors.As(err, &appErr) && appErr.Code == code
}
