package user

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/security"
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

// actorID returns the authenticated principal's user ID for self-operation guards.
func actorID(r *http.Request) (uuid.UUID, error) {
	p, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return uuid.Nil, apperr.Unauthorized(apperr.CodeUnauthorized, "authentication required")
	}
	return p.UserID, nil
}

// List handles GET /api/v1/users.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	query, err := httpx.BindQuery[ListQuery](r)
	if err != nil {
		return err
	}

	resp, err := h.svc.List(r.Context(), query)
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
	actor, err := actorID(r)
	if err != nil {
		return err
	}
	u, err := h.svc.Update(r.Context(), actor, id, req)
	if err != nil {
		return err
	}
	httpx.OK(w, u)
	return nil
}

// ResetPassword handles PUT /api/v1/users/{id}/password.
func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}
	req, err := httpx.BindJSON[ResetPasswordRequest](w, r)
	if err != nil {
		return err
	}
	actor, err := actorID(r)
	if err != nil {
		return err
	}
	if err := h.svc.ResetPassword(r.Context(), actor, id, req); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// Delete handles DELETE /api/v1/users/{id}.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}
	actor, err := actorID(r)
	if err != nil {
		return err
	}
	if err := h.svc.Delete(r.Context(), actor, id); err != nil {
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
	if ids == nil {
		ids = []uuid.UUID{}
	}
	httpx.OK(w, RoleIDsResponse{RoleIDs: ids})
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
	actor, err := actorID(r)
	if err != nil {
		return err
	}
	if err := h.svc.SetRoles(r.Context(), actor, id, req.RoleIDs); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// RevokeSessions handles DELETE /api/v1/users/{id}/sessions.
func (h *Handler) RevokeSessions(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}
	actor, err := actorID(r)
	if err != nil {
		return err
	}
	if err := h.svc.RevokeSessions(r.Context(), actor, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
