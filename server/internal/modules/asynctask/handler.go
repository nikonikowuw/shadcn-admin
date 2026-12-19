package asynctask

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/security"
)

// Handler exposes REST and SSE HTTP endpoints for the async task center.
type Handler struct {
	svc       *Service
	broker    *Broker
	perms     PermissionChecker
	res       *httpx.Responder
	authMW    func(http.Handler) http.Handler
	heartbeat time.Duration
	log       *slog.Logger
}

// NewHandler constructs an asynctask HTTP handler.
func NewHandler(
	svc *Service,
	broker *Broker,
	perms PermissionChecker,
	res *httpx.Responder,
	authMW func(http.Handler) http.Handler,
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
		perms:     perms,
		res:       res,
		authMW:    authMW,
		heartbeat: heartbeat,
		log:       log,
	}
}

// List handles GET /api/v1/tasks.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	q, err := httpx.BindQuery[TaskListQuery](r)
	if err != nil {
		return err
	}

	canReadAll := false
	if q.Scope == "all" {
		canReadAll, err = h.perms.HasPermission(r.Context(), principal.UserID, PermReadAll)
		if err != nil {
			return err
		}
	}

	locale := i18n.LocaleFromContext(r.Context())
	resp, err := h.svc.List(r.Context(), principal.UserID, canReadAll, &q, locale)
	if err != nil {
		return err
	}
	httpx.OK(w, resp)
	return nil
}

// Get handles GET /api/v1/tasks/{id}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}

	canReadAll, err := h.perms.HasPermission(r.Context(), principal.UserID, PermReadAll)
	if err != nil {
		return err
	}

	locale := i18n.LocaleFromContext(r.Context())
	task, err := h.svc.Get(r.Context(), principal.UserID, canReadAll, id, locale)
	if err != nil {
		return err
	}
	httpx.OK(w, task)
	return nil
}

// Cancel handles POST /api/v1/tasks/{id}/cancel.
func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}

	canManage, err := h.perms.HasPermission(r.Context(), principal.UserID, PermManage)
	if err != nil {
		return err
	}

	locale := i18n.LocaleFromContext(r.Context())
	task, err := h.svc.Cancel(r.Context(), principal.UserID, canManage, id, locale)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusAccepted, task)
	return nil
}

// Retry handles POST /api/v1/tasks/{id}/retry.
func (h *Handler) Retry(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}

	canManage, err := h.perms.HasPermission(r.Context(), principal.UserID, PermManage)
	if err != nil {
		return err
	}

	locale := i18n.LocaleFromContext(r.Context())
	task, err := h.svc.Retry(r.Context(), principal.UserID, canManage, id, locale)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusAccepted, task)
	return nil
}

// DownloadArtifact handles GET /api/v1/tasks/{id}/artifact.
func (h *Handler) DownloadArtifact(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}

	canDownloadAll, err := h.perms.HasPermission(r.Context(), principal.UserID, PermDownloadAll)
	if err != nil {
		return err
	}

	dl, err := h.svc.OpenArtifact(r.Context(), principal.UserID, canDownloadAll, id)
	if err != nil {
		return err
	}
	ctx := r.Context()
	defer func() {
		if closeErr := dl.Reader.Close(); closeErr != nil {
			h.log.DebugContext(ctx, "close artifact stream", slog.Any("error", closeErr))
		}
	}()

	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": dl.Name})
	if disposition == "" {
		disposition = `attachment; filename="artifact"`
	}

	w.Header().Set("Content-Type", dl.Mime)
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	if dl.Size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(dl.Size, 10))
	}
	w.WriteHeader(http.StatusOK)
	if _, copyErr := io.Copy(w, dl.Reader); copyErr != nil {
		h.log.DebugContext(r.Context(), "stream artifact interrupted", slog.String("task_id", id.String()), slog.Any("error", copyErr))
	}
	return nil
}

// StreamEvents handles GET /api/v1/tasks/events using Server-Sent Events.
// Clients authenticate via Authorization: Bearer through fetch streaming rather than query tokens.
func (h *Handler) StreamEvents(w http.ResponseWriter, r *http.Request) {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		h.res.WriteError(w, r, apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized"))
		return
	}

	canReadAll, err := h.perms.HasPermission(r.Context(), principal.UserID, PermReadAll)
	if err != nil {
		h.res.WriteError(w, r, err)
		return
	}

	// Use ResponseController instead of w.(http.Flusher) because AccessLogWithIP
	// wraps ResponseWriter and exposes underlying capabilities via Unwrap().
	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Time{}); err != nil {
		h.log.DebugContext(r.Context(), "could not clear write deadline for sse", slog.Any("error", err))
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
		h.log.WarnContext(r.Context(), "response writer does not support flushing for sse", slog.Any("error", flushErr))
		return
	}

	if h.broker == nil {
		<-r.Context().Done()
		return
	}

	ch, unsubscribe := h.broker.Subscribe(principal.UserID, canReadAll)
	defer unsubscribe()

	locale := i18n.LocaleFromContext(r.Context())
	ticker := time.NewTicker(h.heartbeat)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if _, writeErr := fmt.Fprint(w, ": keepalive\n\n"); writeErr != nil {
				return
			}
			if flushErr := rc.Flush(); flushErr != nil {
				return
			}
		case msg, open := <-ch:
			if !open {
				return
			}
			if msg.Type == "resync" {
				if _, writeErr := fmt.Fprint(w, "event: resync\ndata: {}\n\n"); writeErr != nil {
					return
				}
				if flushErr := rc.Flush(); flushErr != nil {
					return
				}
				continue
			}

			ev := msg.Event
			if ev.ErrorCode != nil && *ev.ErrorCode != "" {
				ev.ErrorMessage = h.svc.translateCode(locale, *ev.ErrorCode)
			}
			data, marshalErr := json.Marshal(ev)
			if marshalErr != nil {
				continue
			}
			if _, writeErr := fmt.Fprintf(w, "event: task\ndata: %s\n\n", data); writeErr != nil {
				return
			}
			if flushErr := rc.Flush(); flushErr != nil {
				return
			}
		}
	}
}
