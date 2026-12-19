// Package auth implements the L2 authentication and authorization vertical slice:
// registration, login, short-lived Bearer Access JWT, HttpOnly Refresh Cookie rotation
// with family reuse detection, profile management, and role guards.
package auth

import (
	"net/http"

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
	CodeEmailAlreadyExists     = "AUTH_EMAIL_ALREADY_EXISTS"
	CodeInvalidCredentials     = "AUTH_INVALID_CREDENTIALS"
	CodeTokenInvalid           = "AUTH_TOKEN_INVALID"
	CodeTokenExpired           = "AUTH_TOKEN_EXPIRED"
	CodeRefreshInvalid         = "AUTH_REFRESH_INVALID"
	CodeRefreshReused          = "AUTH_REFRESH_REUSED"
	CodeRefreshStale           = "AUTH_REFRESH_STALE"
	CodeForbiddenRole          = "AUTH_FORBIDDEN_ROLE"
	CodeInvalidCurrentPassword = "AUTH_INVALID_CURRENT_PASSWORD"
	CodePasswordUnchanged      = "AUTH_PASSWORD_UNCHANGED"
	CodeSessionNotFound        = "AUTH_SESSION_NOT_FOUND"
	CodeRegistrationDisabled   = "AUTH_REGISTRATION_DISABLED"
	CodeAvatarTooLarge         = "AUTH_AVATAR_TOO_LARGE"
	CodeAvatarInvalidMultipart = "AUTH_AVATAR_INVALID_MULTIPART"
	CodeAvatarMissing          = "AUTH_AVATAR_MISSING"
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

// errRefreshStale signals that the presented refresh token was already rotated
// by a concurrent request within the grace window; the client should retry with
// the newer cookie instead of clearing its session.
func errRefreshStale() *apperr.AppError {
	return apperr.Unauthorized(CodeRefreshStale, "session was refreshed concurrently, please retry")
}

// errDisplayNameRequired rejects display names that are empty after trimming.
func errDisplayNameRequired() *apperr.AppError {
	return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "display_name", Tag: "required"}})
}

func errForbiddenRole() *apperr.AppError {
	return apperr.Forbidden(CodeForbiddenRole, "you do not have the required role for this action")
}

func errInvalidCurrentPassword() *apperr.AppError {
	return apperr.BadRequest(CodeInvalidCurrentPassword, "current password is incorrect")
}

func errPasswordUnchanged() *apperr.AppError {
	return apperr.BadRequest(CodePasswordUnchanged, "new password must be different from the current password")
}

func errSessionNotFound() *apperr.AppError {
	return apperr.NotFound(CodeSessionNotFound, "session not found or already revoked")
}

func errRegistrationDisabled() *apperr.AppError {
	return apperr.Forbidden(CodeRegistrationDisabled, "self-service registration is currently disabled")
}

func errAvatarTooLarge() *apperr.AppError {
	return apperr.New(http.StatusRequestEntityTooLarge, CodeAvatarTooLarge, "avatar exceeds maximum allowed size")
}

func errAvatarInvalidMultipart(err error) *apperr.AppError {
	return apperr.BadRequest(CodeAvatarInvalidMultipart, "invalid multipart upload payload").WithCause(err)
}

func errAvatarMissing() *apperr.AppError {
	return apperr.BadRequest(CodeAvatarMissing, "multipart file field is required")
}
