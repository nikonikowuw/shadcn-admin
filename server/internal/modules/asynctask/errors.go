package asynctask

import (
	"errors"
	"net/http"

	"tianshu/server/internal/platform/apperr"
)

// Domain-specific error codes owned by the asynctask module.
const (
	CodeTaskNotFound          = "TASK_NOT_FOUND"
	CodeTaskForbidden         = "TASK_FORBIDDEN"
	CodeTaskInvalidState      = "TASK_INVALID_STATE"
	CodeTaskNotRetryable      = "TASK_NOT_RETRYABLE"
	CodeTaskRetryUnregistered = "TASK_RETRY_NOT_REGISTERED"
	CodeArtifactNotFound      = "TASK_ARTIFACT_NOT_FOUND"
	CodeArtifactExpired       = "TASK_ARTIFACT_EXPIRED"
	CodeTaskExecutionFailed   = "TASK_EXECUTION_FAILED"
	CodeTaskCancelled         = "TASK_CANCELLED"
)

// CodedError carries a stable public error code for task failure persistence and localization.
type CodedError struct {
	Code string
	Err  error
}

// Error implements error.
func (e *CodedError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Code
}

// Unwrap exposes the underlying error for errors.Is/As.
func (e *CodedError) Unwrap() error {
	return e.Err
}

// WrapCodedError attaches a public task error code to err.
func WrapCodedError(code string, err error) error {
	return &CodedError{Code: code, Err: err}
}

func taskErrorCode(err error) string {
	var coded *CodedError
	if errors.As(err, &coded) && coded.Code != "" {
		return coded.Code
	}
	var appErr *apperr.AppError
	if errors.As(err, &appErr) && appErr.Code != "" {
		return appErr.Code
	}
	return CodeTaskExecutionFailed
}

func newInvalidStateError(msg string) error {
	return apperr.New(http.StatusConflict, CodeTaskInvalidState, msg)
}

func newArtifactExpiredError() error {
	return apperr.New(http.StatusGone, CodeArtifactExpired, "task artifact has expired")
}
