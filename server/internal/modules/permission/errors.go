package permission

import (
	"tianshu/server/internal/platform/apperr"
)

// Permission module semantic error codes.
const (
	CodeNotFound        = "PERMISSION_NOT_FOUND"
	CodeAlreadyExists   = "PERMISSION_ALREADY_EXISTS"
	CodeHasChildren     = "PERMISSION_HAS_CHILDREN"
	CodeParentNotFound  = "PERMISSION_PARENT_NOT_FOUND"
	CodeCyclicHierarchy = "PERMISSION_CYCLIC_HIERARCHY"
	CodeSystemImmutable = "PERMISSION_SYSTEM_IMMUTABLE"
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
	return apperr.BadRequest(CodeParentNotFound, "parent permission was not found")
}

func errCyclicHierarchy() *apperr.AppError {
	return apperr.Conflict(CodeCyclicHierarchy, "cannot set a descendant or self as parent permission")
}

func errSystemImmutable() *apperr.AppError {
	return apperr.Forbidden(CodeSystemImmutable, "system permission cannot be deleted or disabled")
}
