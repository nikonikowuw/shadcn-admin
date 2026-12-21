package role

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/security"
)

// Handler serves role HTTP endpoints.
type Handler struct {
	svc    *Service
	res    *httpx.Responder
	authMW func(http.Handler) http.Handler
	permMW func(string) func(http.Handler) http.Handler
}

// NewHandler constructs a role HTTP handler.
func NewHandler(svc *Service, res *httpx.Responder, authMW func(http.Handler) http.Handler, permMW func(string) func(http.Handler) http.Handler) *Handler {
	return &Handler{
		svc:    svc,
		res:    res,
		authMW: authMW,
		permMW: permMW,
	}
}

// List handles GET /api/v1/roles.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	roles, err := h.svc.List(r.Context())
	if err != nil {
		return err
	}
	if roles == nil {
		roles = []DTO{}
	}
	httpx.OK(w, ListResponse{Items: roles})
	return nil
}

// Create handles POST /api/v1/roles.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) error {
	req, err := httpx.BindJSON[CreateRequest](w, r)
	if err != nil {
		return err
	}
	row, err := h.svc.Create(r.Context(), req)
	if err != nil {
		return err
	}
	httpx.Created(w, row)
	return nil
}

// Update handles PATCH /api/v1/roles/{id}.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}
	req, err := httpx.BindJSON[UpdateRequest](w, r)
	if err != nil {
		return err
	}
	row, err := h.svc.Update(r.Context(), id, req)
	if err != nil {
		return err
	}
	httpx.OK(w, row)
	return nil
}

// Delete handles DELETE /api/v1/roles/{id}.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// GetPermissions handles GET /api/v1/roles/{id}/permissions.
func (h *Handler) GetPermissions(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}
	ids, err := h.svc.GetPermissions(r.Context(), id)
	if err != nil {
		return err
	}
	if ids == nil {
		ids = []uuid.UUID{}
	}
	httpx.OK(w, PermissionIDsResponse{PermissionIDs: ids})
	return nil
}

// SetPermissions handles PUT /api/v1/roles/{id}/permissions.
func (h *Handler) SetPermissions(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}
	req, err := httpx.BindJSON[SetPermissionsRequest](w, r)
	if err != nil {
		return err
	}
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "authentication required")
	}
	if err := h.svc.SetPermissionsForActor(r.Context(), principal.UserID, id, req.PermissionIDs); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}
