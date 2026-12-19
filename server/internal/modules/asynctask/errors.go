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
