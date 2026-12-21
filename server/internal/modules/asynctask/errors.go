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

func taskErrorCode(err error) string {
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

type permanentTaskError struct {
	err error
}

func (e *permanentTaskError) Error() string { return e.err.Error() }
func (e *permanentTaskError) Unwrap() error { return e.err }

// NonRetryableError marks err as a terminal task failure that must not be retried.
// Unlike river.JobCancel, it records status=failed with err's domain error code.
func NonRetryableError(err error) error {
	if err == nil {
		return nil
	}
	return &permanentTaskError{err: err}
}
