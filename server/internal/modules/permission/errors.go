package permission

import (
	"errors"

	"tianshu/server/internal/platform/apperr"
)

// Permission module semantic error codes.
const (
	CodeNotFound        = "PERMISSION_NOT_FOUND"
	CodeAlreadyExists   = "PERMISSION_ALREADY_EXISTS"
	CodeHasChildren     = "PERMISSION_HAS_CHILDREN"
	CodeParentNotFound  = "PERMISSION_PARENT_NOT_FOUND"
	CodeCyclicHierarchy = "PERMISSION_CYCLIC_HIERARCHY"
)

// Allowed permission types and statuses.
const (
	TypeMenu   = "menu"
	TypeButton = "button"
	TypeAPI    = "api"

	StatusActive   = "active"
	StatusDisabled = "disabled"
)

func errNotFound() *apperr.AppError {
	return apperr.NotFound(CodeNotFound, "permission was not found")
}

func errAlreadyExists() *apperr.AppError {
	return apperr.Conflict(CodeAlreadyExists, "permission code already exists")
}

func errHasChildren() *apperr.AppError {
	return apperr.Conflict(CodeHasChildren, "permission has child nodes and cannot be deleted")
}

func errParentNotFound() *apperr.AppError {
	return apperr.NotFound(CodeParentNotFound, "parent permission was not found")
}

func errCyclicHierarchy() *apperr.AppError {
	return apperr.Conflict(CodeCyclicHierarchy, "cannot set a descendant or self as parent permission")
}

func isAppErrCode(err error, code string) bool {
	var appErr *apperr.AppError
	return errors.As(err, &appErr) && appErr.Code == code
}
