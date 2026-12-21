// Package apperr defines the canonical application error model and error codes.
package apperr

import (
	"errors"
	"fmt"
	"net/http"
)

// Standard machine-readable error codes in SCREAMING_SNAKE_CASE.
const (
	CodeBadRequest         = "BAD_REQUEST"
	CodeValidationFailed   = "VALIDATION_FAILED"
	CodeUnauthorized       = "UNAUTHORIZED"
	CodeForbidden          = "FORBIDDEN"
	CodeMethodNotAllowed   = "METHOD_NOT_ALLOWED"
	CodePayloadTooLarge    = "PAYLOAD_TOO_LARGE"
	CodeNotFound           = "RESOURCE_NOT_FOUND"
	CodeConflict           = "RESOURCE_CONFLICT"
	CodeRateLimited        = "RATE_LIMITED"
	CodeServiceUnavailable = "SERVICE_UNAVAILABLE"
	CodeInternal           = "INTERNAL_ERROR"
)

// FieldDetail describes a single field-level validation failure for client form rendering.
type FieldDetail struct {
	Field string `json:"field"`
	Tag   string `json:"tag"`
	Param string `json:"param,omitempty"`
}

// AppError represents a structured domain or HTTP error with an internal cause that is never serialized.
type AppError struct {
	HTTPStatus int           `json:"-"`
	Code       string        `json:"code"`
	Message    string        `json:"message"`
	Details    []FieldDetail `json:"details,omitempty"`
	Cause      error         `json:"-"`
}

// Error implements the error interface.
func (e *AppError) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap returns the underlying internal error for errors.Is / errors.As traversal.
func (e *AppError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// WithCause attaches an internal root cause error without exposing it to API clients.
func (e *AppError) WithCause(err error) *AppError {
	if e == nil {
		return nil
	}
	cp := *e
	cp.Cause = err
	return &cp
}

// New constructs a new AppError with explicit HTTP status, semantic code, and fallback message.
func New(status int, code, message string) *AppError {
	return &AppError{
		HTTPStatus: status,
		Code:       code,
		Message:    message,
	}
}

// BadRequest creates a 400 error.
func BadRequest(code, message string) *AppError {
	if code == "" {
		code = CodeBadRequest
	}
	return New(http.StatusBadRequest, code, message)
}

// ValidationFailed creates a 422 error carrying structured field validation details.
func ValidationFailed(details []FieldDetail) *AppError {
	return &AppError{
		HTTPStatus: http.StatusUnprocessableEntity,
		Code:       CodeValidationFailed,
		Message:    "request validation failed",
		Details:    details,
	}
}

// Unauthorized creates a 401 error.
func Unauthorized(code, message string) *AppError {
	if code == "" {
		code = CodeUnauthorized
	}
	return New(http.StatusUnauthorized, code, message)
}

// Forbidden creates a 403 error.
func Forbidden(code, message string) *AppError {
	if code == "" {
		code = CodeForbidden
	}
	return New(http.StatusForbidden, code, message)
}

// MethodNotAllowed creates a 405 error.
func MethodNotAllowed(code, message string) *AppError {
	if code == "" {
		code = CodeMethodNotAllowed
	}
	return New(http.StatusMethodNotAllowed, code, message)
}

// PayloadTooLarge creates a 413 error.
func PayloadTooLarge(code, message string) *AppError {
	if code == "" {
		code = CodePayloadTooLarge
	}
	return New(http.StatusRequestEntityTooLarge, code, message)
}

// NotFound creates a 404 error.
func NotFound(code, message string) *AppError {
	if code == "" {
		code = CodeNotFound
	}
	return New(http.StatusNotFound, code, message)
}

// Conflict creates a 409 error.
func Conflict(code, message string) *AppError {
	if code == "" {
		code = CodeConflict
	}
	return New(http.StatusConflict, code, message)
}

// RateLimited creates a 429 error.
func RateLimited() *AppError {
	return New(http.StatusTooManyRequests, CodeRateLimited, "too many requests")
}

// Internal wraps an unexpected server error for redacted 500 responses.
func Internal(cause error) *AppError {
	return &AppError{
		HTTPStatus: http.StatusInternalServerError,
		Code:       CodeInternal,
		Message:    "internal server error",
		Cause:      cause,
	}
}

// As extracts an *AppError from err if present in the error chain.
func As(err error) (*AppError, bool) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr, true
	}
	return nil, false
}

// HasCode reports whether err wraps an *AppError with the given semantic code.
func HasCode(err error, code string) bool {
	var appErr *AppError
	return errors.As(err, &appErr) && appErr.Code == code
}
