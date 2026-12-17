package item

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/security"
)

// Handler exposes HTTP endpoints for the item reference module.
type Handler struct {
	svc    *Service
	res    *httpx.Responder
	authMW func(http.Handler) http.Handler
}

// NewHandler creates an item HTTP handler.
func NewHandler(svc *Service, res *httpx.Responder, authMW func(http.Handler) http.Handler) *Handler {
	return &Handler{
		svc:    svc,
		res:    res,
		authMW: authMW,
	}
}

// List handles GET /api/v1/items.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	caller, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "authentication required")
	}

	query, err := httpx.BindQuery[ListQuery](r)
	if err != nil {
		return err
	}

	resp, err := h.svc.List(r.Context(), caller, &query)
	if err != nil {
		return err
	}

	httpx.OK(w, resp)
	return nil
}

// Create handles POST /api/v1/items.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) error {
	caller, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "authentication required")
	}

	req, err := httpx.BindJSON[CreateRequest](w, r)
	if err != nil {
		return err
	}

	created, err := h.svc.Create(r.Context(), caller, req)
	if err != nil {
		return err
	}

	httpx.Created(w, created)
	return nil
}

// Get handles GET /api/v1/items/{id}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) error {
	caller, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "authentication required")
	}

	id, err := parseIDParam(r)
	if err != nil {
		return err
	}

	found, err := h.svc.Get(r.Context(), caller, id)
	if err != nil {
		return err
	}

	httpx.OK(w, found)
	return nil
}

// Update handles PATCH /api/v1/items/{id}.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) error {
	caller, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "authentication required")
	}

	id, err := parseIDParam(r)
	if err != nil {
		return err
	}

	req, err := httpx.BindJSON[UpdateRequest](w, r)
	if err != nil {
		return err
	}

	updated, err := h.svc.Update(r.Context(), caller, id, req)
	if err != nil {
		return err
	}

	httpx.OK(w, updated)
	return nil
}

// Delete handles DELETE /api/v1/items/{id}.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) error {
	caller, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "authentication required")
	}

	id, err := parseIDParam(r)
	if err != nil {
		return err
	}

	if err := h.svc.Delete(r.Context(), caller, id); err != nil {
		return err
	}

	httpx.NoContent(w)
	return nil
}

// BatchDelete handles POST /api/v1/items/batch-delete.
func (h *Handler) BatchDelete(w http.ResponseWriter, r *http.Request) error {
	caller, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "authentication required")
	}

	req, err := httpx.BindJSON[BatchDeleteRequest](w, r)
	if err != nil {
		return err
	}

	affected, err := h.svc.BatchDelete(r.Context(), caller, &req)
	if err != nil {
		return err
	}

	httpx.OK(w, BatchResultResponse{Affected: affected})
	return nil
}

// BatchUpdateStatus handles POST /api/v1/items/batch-status.
func (h *Handler) BatchUpdateStatus(w http.ResponseWriter, r *http.Request) error {
	caller, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "authentication required")
	}

	req, err := httpx.BindJSON[BatchUpdateStatusRequest](w, r)
	if err != nil {
		return err
	}

	affected, err := h.svc.BatchUpdateStatus(r.Context(), caller, &req)
	if err != nil {
		return err
	}

	httpx.OK(w, BatchResultResponse{Affected: affected})
	return nil
}

func parseIDParam(r *http.Request) (uuid.UUID, error) {
	raw := chi.URLParam(r, "id")
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, apperr.BadRequest(apperr.CodeBadRequest, "invalid item id")
	}
	return id, nil
}
