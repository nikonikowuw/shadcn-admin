package user

import (
	"errors"

	"tianshu/server/internal/platform/apperr"
)

// User module semantic error codes.
const (
	CodeNotFound               = "USER_NOT_FOUND"
	CodeAlreadyExists          = "USER_ALREADY_EXISTS"
	CodeSelfOperationForbidden = "USER_SELF_OPERATION_FORBIDDEN"
	CodeRoleNotFound           = "USER_ROLE_NOT_FOUND"
	CodeSuperAdminRequired     = "USER_SUPER_ADMIN_REQUIRED"
)

// Allowed user statuses.
const (
	StatusActive   = "active"
	StatusDisabled = "disabled"
)

func errNotFound() *apperr.AppError {
	return apperr.NotFound(CodeNotFound, "user was not found")
}

func errAlreadyExists() *apperr.AppError {
	return apperr.Conflict(CodeAlreadyExists, "user email already exists")
}

// errSelfOperation blocks destructive account changes against the caller's own account,
// preventing an administrator from locking themselves out of the console.
func errSelfOperation() *apperr.AppError {
	return apperr.Forbidden(CodeSelfOperationForbidden, "cannot perform this operation on your own account")
}

func errRoleNotFound() *apperr.AppError {
	return apperr.BadRequest(CodeRoleNotFound, "one or more referenced roles were not found")
}

func errSuperAdminRequired() *apperr.AppError {
	return apperr.Forbidden(CodeSuperAdminRequired, "only super_admin may manage super_admin accounts or assign the super_admin role")
}

func isAppErrCode(err error, code string) bool {
	var appErr *apperr.AppError
	return errors.As(err, &appErr) && appErr.Code == code
}
