package user

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
)

// Handler serves user HTTP endpoints.
type Handler struct {
	svc    *Service
	res    *httpx.Responder
	authMW func(http.Handler) http.Handler
	permMW func(string) func(http.Handler) http.Handler
}

// NewHandler constructs a user HTTP handler.
func NewHandler(svc *Service, res *httpx.Responder, authMW func(http.Handler) http.Handler, permMW func(string) func(http.Handler) http.Handler) *Handler {
	return &Handler{
		svc:    svc,
		res:    res,
		authMW: authMW,
		permMW: permMW,
	}
}

// List handles GET /api/v1/users.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	page, err := strconv.Atoi(q.Get("page"))
	if err != nil {
		page = 1
	}
	limit, err := strconv.Atoi(q.Get("limit"))
	if err != nil {
		limit = 20
	}

	resp, err := h.svc.List(r.Context(), q.Get("search"), q.Get("status"), page, limit)
	if err != nil {
		return err
	}
	httpx.OK(w, resp)
	return nil
}

// Create handles POST /api/v1/users.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) error {
	req, err := httpx.BindJSON[CreateRequest](w, r)
	if err != nil {
		return err
	}
	u, err := h.svc.Create(r.Context(), req)
	if err != nil {
		return err
	}
	httpx.Created(w, u)
	return nil
}

// Update handles PATCH /api/v1/users/{id}.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}
	req, err := httpx.BindJSON[UpdateRequest](w, r)
	if err != nil {
		return err
	}
	u, err := h.svc.Update(r.Context(), id, req)
	if err != nil {
		return err
	}
	httpx.OK(w, u)
	return nil
}

// Delete handles DELETE /api/v1/users/{id}.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// GetRoles handles GET /api/v1/users/{id}/roles.
func (h *Handler) GetRoles(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}
	ids, err := h.svc.GetRoles(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, ids)
	return nil
}

// SetRoles handles PUT /api/v1/users/{id}/roles.
func (h *Handler) SetRoles(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}
	req, err := httpx.BindJSON[SetRolesRequest](w, r)
	if err != nil {
		return err
	}
	if err := h.svc.SetRoles(r.Context(), id, req.RoleIDs); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
