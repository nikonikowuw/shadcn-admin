package notification

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/security"
)

// Handler exposes REST and SSE HTTP endpoints for notifications and announcements.
type Handler struct {
	svc       *Service
	broker    *Broker
	res       *httpx.Responder
	authMW    func(http.Handler) http.Handler
	permMW    func(string) func(http.Handler) http.Handler
	heartbeat time.Duration
	log       *slog.Logger
}

// NewHandler constructs a notification HTTP handler.
func NewHandler(
	svc *Service,
	broker *Broker,
	res *httpx.Responder,
	authMW func(http.Handler) http.Handler,
	permMW func(string) func(http.Handler) http.Handler,
	heartbeat time.Duration,
	log *slog.Logger,
) *Handler {
	if heartbeat <= 0 {
		heartbeat = 20 * time.Second
	}
	if log == nil {
		log = slog.Default()
	}
	return &Handler{
		svc:       svc,
		broker:    broker,
		res:       res,
		authMW:    authMW,
		permMW:    permMW,
		heartbeat: heartbeat,
		log:       log,
	}
}

// ListNotifications handles GET /api/v1/notifications.
func (h *Handler) ListNotifications(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	q, err := httpx.BindQuery[ListQuery](r)
	if err != nil {
		return err
	}

	resp, err := h.svc.ListNotifications(r.Context(), principal.UserID, &q)
	if err != nil {
		return err
	}
	httpx.OK(w, resp)
	return nil
}

// UnreadCount handles GET /api/v1/notifications/unread-count.
func (h *Handler) UnreadCount(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	counts, err := h.svc.UnreadCount(r.Context(), principal.UserID)
	if err != nil {
		return err
	}
	httpx.OK(w, counts)
	return nil
}

// MarkNotificationRead handles PATCH /api/v1/notifications/{id}/read.
func (h *Handler) MarkNotificationRead(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}

	if err := h.svc.MarkNotificationRead(r.Context(), principal.UserID, id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// MarkAllRead handles POST /api/v1/notifications/read-all.
func (h *Handler) MarkAllRead(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	if err := h.svc.MarkAllRead(r.Context(), principal.UserID); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// DeleteNotification handles DELETE /api/v1/notifications/{id}.
func (h *Handler) DeleteNotification(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}

	if err := h.svc.DeleteNotification(r.Context(), principal.UserID, id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// ListActiveAnnouncements handles GET /api/v1/announcements/active.
func (h *Handler) ListActiveAnnouncements(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	items, err := h.svc.ListActiveAnnouncements(r.Context(), principal.UserID)
	if err != nil {
		return err
	}
	if items == nil {
		items = []ActiveAnnouncementDTO{}
	}
	httpx.OK(w, ActiveAnnouncementListResponse{Items: items})
	return nil
}

// MarkAnnouncementRead handles PATCH /api/v1/announcements/{id}/read.
func (h *Handler) MarkAnnouncementRead(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}

	if err := h.svc.MarkAnnouncementRead(r.Context(), principal.UserID, id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// ListAnnouncements handles admin GET /api/v1/announcements.
func (h *Handler) ListAnnouncements(w http.ResponseWriter, r *http.Request) error {
	q, err := httpx.BindQuery[AnnouncementListQuery](r)
	if err != nil {
		return err
	}

	resp, err := h.svc.ListAnnouncements(r.Context(), &q)
	if err != nil {
		return err
	}
	httpx.OK(w, resp)
	return nil
}

// CreateAnnouncement handles admin POST /api/v1/announcements.
func (h *Handler) CreateAnnouncement(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	req, err := httpx.BindJSON[CreateAnnouncementRequest](w, r)
	if err != nil {
		return err
	}

	dto, err := h.svc.CreateAnnouncement(r.Context(), principal.UserID, &req)
	if err != nil {
		return err
	}
	httpx.Created(w, dto)
	return nil
}

// UpdateAnnouncement handles admin PUT /api/v1/announcements/{id}.
func (h *Handler) UpdateAnnouncement(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}

	req, err := httpx.BindJSON[UpdateAnnouncementRequest](w, r)
	if err != nil {
		return err
	}

	dto, err := h.svc.UpdateAnnouncement(r.Context(), principal.UserID, id, &req)
	if err != nil {
		return err
	}
	httpx.OK(w, dto)
	return nil
}

// DeleteAnnouncement handles admin DELETE /api/v1/announcements/{id}.
func (h *Handler) DeleteAnnouncement(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}

	if err := h.svc.DeleteAnnouncement(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// BatchUpdateAnnouncementStatus handles admin POST /api/v1/announcements/batch-status.
func (h *Handler) BatchUpdateAnnouncementStatus(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	req, err := httpx.BindJSON[BatchAnnouncementStatusRequest](w, r)
	if err != nil {
		return err
	}

	resp, err := h.svc.BatchUpdateAnnouncementStatus(r.Context(), principal.UserID, &req)
	if err != nil {
		return err
	}
	httpx.OK(w, resp)
	return nil
}

// BatchDeleteAnnouncements handles admin POST /api/v1/announcements/batch-delete.
func (h *Handler) BatchDeleteAnnouncements(w http.ResponseWriter, r *http.Request) error {
	req, err := httpx.BindJSON[BatchAnnouncementDeleteRequest](w, r)
	if err != nil {
		return err
	}

	resp, err := h.svc.BatchDeleteAnnouncements(r.Context(), &req)
	if err != nil {
		return err
	}
	httpx.OK(w, resp)
	return nil
}

// StreamEvents handles GET /api/v1/notifications/events using Server-Sent Events.
// Clients authenticate via Authorization: Bearer through fetch streaming.
func (h *Handler) StreamEvents(w http.ResponseWriter, r *http.Request) {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		h.res.WriteError(w, r, apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized"))
		return
	}

	// Use ResponseController instead of w.(http.Flusher) because AccessLogWithIP wraps ResponseWriter.
	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Time{}); err != nil {
		h.log.DebugContext(r.Context(), "could not clear write deadline for notification sse", slog.Any("error", err))
	}

	// Register before the connected frame so the browser cannot miss events in between.
	var sub *Subscription
	if h.broker != nil {
		sub = h.broker.Subscribe(principal.UserID)
		defer sub.Close()
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	if _, writeErr := fmt.Fprint(w, ": connected\n\n"); writeErr != nil {
		return
	}
	if flushErr := rc.Flush(); flushErr != nil {
		if !errors.Is(flushErr, http.ErrNotSupported) {
			return
		}
		h.log.WarnContext(r.Context(), "response writer does not support flushing for notification sse", slog.Any("error", flushErr))
		return
	}

	if sub == nil {
		<-r.Context().Done()
		return
	}

	ticker := time.NewTicker(h.heartbeat)
	defer ticker.Stop()

	writeResync := func() bool {
		if _, writeErr := fmt.Fprint(w, "event: resync\ndata: {}\n\n"); writeErr != nil {
			return false
		}
		return rc.Flush() == nil
	}

	for {
		if sub.TakeResync() && !writeResync() {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if sub.TakeResync() {
				if !writeResync() {
					return
				}
				continue
			}
			if _, writeErr := fmt.Fprint(w, ": keepalive\n\n"); writeErr != nil {
				return
			}
			if flushErr := rc.Flush(); flushErr != nil {
				return
			}
		case msg, open := <-sub.Events:
			if !open {
				return
			}
			if msg.Type == "resync" {
				if !writeResync() {
					return
				}
				continue
			}

			data, marshalErr := json.Marshal(msg.Event)
			if marshalErr != nil {
				continue
			}
			if _, writeErr := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", msg.Type, data); writeErr != nil {
				return
			}
			if flushErr := rc.Flush(); flushErr != nil {
				return
			}
		}
	}
}
