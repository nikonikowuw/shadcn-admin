package auditlog

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/modules/asynctask"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
)

// Handler serves audit log query HTTP endpoints.
type Handler struct {
	svc     *Service
	taskSvc *asynctask.Service
	res     *httpx.Responder
	authMW  func(http.Handler) http.Handler
	permMW  func(string) func(http.Handler) http.Handler
}

// NewHandler constructs an auditlog HTTP handler.
func NewHandler(svc *Service, res *httpx.Responder, authMW func(http.Handler) http.Handler, permMW func(string) func(http.Handler) http.Handler) *Handler {
	return &Handler{
		svc:    svc,
		res:    res,
		authMW: authMW,
		permMW: permMW,
	}
}

// ListOperations handles GET /api/v1/audit-logs/operations.
func (h *Handler) ListOperations(w http.ResponseWriter, r *http.Request) error {
	q, err := httpx.BindQuery[OperationLogQuery](r)
	if err != nil {
		return err
	}
	tr, err := parseTimeRange(q.StartAt, q.EndAt)
	if err != nil {
		return err
	}

	resp, err := h.svc.ListOperationLogs(r.Context(), &OperationLogFilter{
		Search:    q.Search,
		Module:    q.Module,
		Method:    q.Method,
		Status:    q.Status,
		StartAt:   tr.start,
		EndAt:     tr.end,
		SortBy:    q.SortBy,
		SortOrder: q.SortOrder,
		Page:      q.Page,
		Limit:     q.Limit,
	})
	if err != nil {
		return err
	}
	httpx.OK(w, resp)
	return nil
}

// GetOperation handles GET /api/v1/audit-logs/operations/{id}.
func (h *Handler) GetOperation(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}
	item, err := h.svc.GetOperationLog(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, item)
	return nil
}

// ListLogins handles GET /api/v1/audit-logs/logins.
func (h *Handler) ListLogins(w http.ResponseWriter, r *http.Request) error {
	q, err := httpx.BindQuery[LoginLogQuery](r)
	if err != nil {
		return err
	}
	tr, err := parseTimeRange(q.StartAt, q.EndAt)
	if err != nil {
		return err
	}

	resp, err := h.svc.ListLoginLogs(r.Context(), &LoginLogFilter{
		Search:    q.Search,
		Event:     q.Event,
		Status:    q.Status,
		StartAt:   tr.start,
		EndAt:     tr.end,
		SortBy:    q.SortBy,
		SortOrder: q.SortOrder,
		Page:      q.Page,
		Limit:     q.Limit,
	})
	if err != nil {
		return err
	}
	httpx.OK(w, resp)
	return nil
}

// GetLogin handles GET /api/v1/audit-logs/logins/{id}.
func (h *Handler) GetLogin(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}
	item, err := h.svc.GetLoginLog(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, item)
	return nil
}
