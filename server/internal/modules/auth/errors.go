// Package auth implements the L2 authentication and authorization vertical slice:
// registration, login, short-lived Bearer Access JWT, HttpOnly Refresh Cookie rotation
// with family reuse detection, profile management, and role guards.
package auth

import (
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/security"
)

// Built-in authorization roles re-exported from platform/security for convenience.
const (
	RoleUser  = security.RoleUser
	RoleAdmin = security.RoleAdmin
)

// Auth module semantic error codes.
//
//nolint:gosec // Semantic error code identifiers, not credentials.
const (
	CodeEmailAlreadyExists = "AUTH_EMAIL_ALREADY_EXISTS"
	CodeInvalidCredentials = "AUTH_INVALID_CREDENTIALS"
	CodeTokenInvalid       = "AUTH_TOKEN_INVALID"
	CodeTokenExpired       = "AUTH_TOKEN_EXPIRED"
	CodeRefreshInvalid     = "AUTH_REFRESH_INVALID"
	CodeRefreshReused      = "AUTH_REFRESH_REUSED"
	CodeForbiddenRole      = "AUTH_FORBIDDEN_ROLE"
)

func errEmailAlreadyExists() *apperr.AppError {
	return apperr.Conflict(CodeEmailAlreadyExists, "an account with this email already exists")
}

func errInvalidCredentials() *apperr.AppError {
	return apperr.Unauthorized(CodeInvalidCredentials, "invalid email or password")
}

func errTokenInvalid() *apperr.AppError {
	return apperr.Unauthorized(CodeTokenInvalid, "access token is invalid")
}

func errTokenExpired() *apperr.AppError {
	return apperr.Unauthorized(CodeTokenExpired, "access token has expired")
}

func errRefreshInvalid() *apperr.AppError {
	return apperr.Unauthorized(CodeRefreshInvalid, "session has expired, please sign in again")
}

func errRefreshReused() *apperr.AppError {
	return apperr.Unauthorized(CodeRefreshReused, "suspicious session activity detected, please sign in again")
}

func errForbiddenRole() *apperr.AppError {
	return apperr.Forbidden(CodeForbiddenRole, "you do not have the required role for this action")
}
