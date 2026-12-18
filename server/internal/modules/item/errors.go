// Package item is the standard reference business module demonstrating vertical slicing,
// static sqlc persistence, dynamic pgx.NamedArgs filtering/sorting, and ownership checks.
package item

import "tianshu/server/internal/platform/apperr"

// Item module semantic error codes.
const (
	CodeNotFound = "ITEM_NOT_FOUND"
)

// Allowed item lifecycle statuses.
const (
	StatusDraft    = "draft"
	StatusActive   = "active"
	StatusArchived = "archived"
)

func errNotFound() *apperr.AppError {
	return apperr.NotFound(CodeNotFound, "item was not found")
}

func errTitleRequired() *apperr.AppError {
	return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "title", Tag: "required"}})
}
