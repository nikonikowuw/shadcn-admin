// Package apikey manages user-scoped personal API keys for programmatic and MCP access.
package apikey

import "tianshu/server/internal/platform/apperr"

// API key module semantic error codes.
const (
	CodeNotFound     = "API_KEY_NOT_FOUND"
	CodeNameExists   = "API_KEY_NAME_EXISTS"
	CodeInvalidScope = "API_KEY_INVALID_SCOPE"
	CodeInvalidKey   = "API_KEY_INVALID"
	CodeExpiredKey   = "API_KEY_EXPIRED"
	CodeUnauthorized = "API_KEY_UNAUTHORIZED"
)

func errNotFound() *apperr.AppError {
	return apperr.NotFound(CodeNotFound, "api key was not found")
}

func errNameExists() *apperr.AppError {
	return apperr.Conflict(CodeNameExists, "an active API key with this name already exists")
}

func errInvalidScope() *apperr.AppError {
	return apperr.Forbidden(CodeInvalidScope, "requested scope exceeds caller permissions")
}
