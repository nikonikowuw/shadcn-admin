package notification

import (
	"net/http"

	"tianshu/server/internal/platform/apperr"
)

// Error codes returned by the notification module.
const (
	CodeNotificationNotFound        = "NOTIFICATION_NOT_FOUND"
	CodeAnnouncementNotFound        = "ANNOUNCEMENT_NOT_FOUND"
	CodeAnnouncementTimeWindowError = "ANNOUNCEMENT_TIME_WINDOW_INVALID"
	CodeActionURLInvalid            = "NOTIFICATION_ACTION_URL_INVALID"
)

func errNotificationNotFound() *apperr.AppError {
	return apperr.NotFound(CodeNotificationNotFound, "notification not found")
}

func errAnnouncementNotFound() *apperr.AppError {
	return apperr.NotFound(CodeAnnouncementNotFound, "announcement not found")
}

func errInvalidTimeWindow() *apperr.AppError {
	return apperr.New(http.StatusBadRequest, CodeAnnouncementTimeWindowError, "expires_at must be after starts_at")
}

func errInvalidActionURL() *apperr.AppError {
	return apperr.New(http.StatusBadRequest, CodeActionURLInvalid, "action_url must be a safe internal path")
}
