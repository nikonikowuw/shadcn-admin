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
	CodeEmailAlreadyExists        = "AUTH_EMAIL_ALREADY_EXISTS"
	CodeInvalidCredentials        = "AUTH_INVALID_CREDENTIALS"
	CodeTokenInvalid              = "AUTH_TOKEN_INVALID"
	CodeTokenExpired              = "AUTH_TOKEN_EXPIRED"
	CodeRefreshInvalid            = "AUTH_REFRESH_INVALID"
	CodeRefreshReused             = "AUTH_REFRESH_REUSED"
	CodeRefreshStale              = "AUTH_REFRESH_STALE"
	CodeForbiddenRole             = "AUTH_FORBIDDEN_ROLE"
	CodeInvalidCurrentPassword    = "AUTH_INVALID_CURRENT_PASSWORD"
	CodePasswordUnchanged         = "AUTH_PASSWORD_UNCHANGED"
	CodeSessionNotFound           = "AUTH_SESSION_NOT_FOUND"
	CodeRegistrationDisabled      = "AUTH_REGISTRATION_DISABLED"
	CodeEmailDomainNotAllowed     = "AUTH_EMAIL_DOMAIN_NOT_ALLOWED"
	CodeAvatarTooLarge            = "AUTH_AVATAR_TOO_LARGE"
	CodeAvatarInvalidMultipart    = "AUTH_AVATAR_INVALID_MULTIPART"
	CodeAvatarMissing             = "AUTH_AVATAR_MISSING"
	CodeOAuthDisabled             = "AUTH_OAUTH_DISABLED"
	CodeOAuthProviderNotFound     = "AUTH_OAUTH_PROVIDER_NOT_FOUND"
	CodeOAuthStateInvalid         = "AUTH_OAUTH_STATE_INVALID"
	CodeOAuthCancelled            = "AUTH_OAUTH_CANCELLED"
	CodeOAuthFailed               = "AUTH_OAUTH_FAILED"
	CodeOAuthEmailRequired        = "AUTH_OAUTH_EMAIL_REQUIRED"
	CodeOAuthEmailUnverified      = "AUTH_OAUTH_EMAIL_UNVERIFIED"
	CodeOAuthAccountExists        = "AUTH_OAUTH_ACCOUNT_EXISTS"
	CodeOAuthNotInitialized       = "AUTH_OAUTH_NOT_INITIALIZED"
	CodeOAuthEncryptionKeyMissing = "AUTH_OAUTH_ENCRYPTION_KEY_MISSING"
	CodeOAuthBuiltinDelete        = "AUTH_OAUTH_BUILTIN_DELETE"
	CodeOAuthSecretRequired       = "AUTH_OAUTH_SECRET_REQUIRED"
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

func errEmailDomainNotAllowed() *apperr.AppError {
	return apperr.Forbidden(CodeEmailDomainNotAllowed, "registration is restricted to approved email domains")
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

func errOAuthDisabled() *apperr.AppError {
	return apperr.NotFound(CodeOAuthDisabled, "oauth login is not enabled")
}

func errOAuthProviderNotFound() *apperr.AppError {
	return apperr.NotFound(CodeOAuthProviderNotFound, "oauth provider is not configured")
}

func errOAuthFailed(err error) *apperr.AppError {
	return apperr.New(http.StatusBadGateway, CodeOAuthFailed, "oauth authentication failed").WithCause(err)
}

func errOAuthEmailRequired() *apperr.AppError {
	return apperr.BadRequest(CodeOAuthEmailRequired, "oauth provider did not return an email address")
}

func errOAuthEmailUnverified() *apperr.AppError {
	return apperr.Forbidden(CodeOAuthEmailUnverified, "oauth email address must be verified")
}

func errOAuthAccountExists() *apperr.AppError {
	return apperr.Conflict(CodeOAuthAccountExists, "an account with this email already exists; sign in with your password instead")
}

func errOAuthNotInitialized() *apperr.AppError {
	return apperr.Conflict(CodeOAuthNotInitialized, "system must be initialized before using oauth sign-in")
}

func errOAuthEncryptionKeyMissing() *apperr.AppError {
	return apperr.BadRequest(CodeOAuthEncryptionKeyMissing, "auth.oauth.encryption_key must be configured in production before saving OAuth client secrets")
}

func errOAuthBuiltinDelete() *apperr.AppError {
	return apperr.BadRequest(CodeOAuthBuiltinDelete, "built-in oauth providers cannot be deleted")
}

func errOAuthSecretRequired() *apperr.AppError {
	return apperr.BadRequest(CodeOAuthSecretRequired, "client secret is required when enabling an oauth provider")
}
