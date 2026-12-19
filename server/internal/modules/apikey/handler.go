package apikey

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/security"
)

// PermissionLister returns the effective permission codes for a user.
type PermissionLister interface {
	ListUserPermissionCodes(ctx context.Context, userID uuid.UUID) ([]string, error)
}

// Handler exposes HTTP endpoints for managing personal API keys.
type Handler struct {
	service *Service
	perms   PermissionLister
	res     *httpx.Responder
	authMW  func(http.Handler) http.Handler
}

// NewHandler constructs a Handler.
func NewHandler(service *Service, perms PermissionLister, res *httpx.Responder, authMW func(http.Handler) http.Handler) *Handler {
	return &Handler{
		service: service,
		perms:   perms,
		res:     res,
		authMW:  authMW,
	}
}

// List returns all active API keys owned by the authenticated user.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		h.res.WriteError(w, r, apperr.Unauthorized(CodeUnauthorized, "unauthorized"))
		return
	}

	keys, err := h.service.ListByUser(r.Context(), principal.UserID)
	if err != nil {
		h.res.WriteError(w, r, err)
		return
	}
	if keys == nil {
		keys = []Response{}
	}
	httpx.OK(w, ListResponse{Items: keys})
}

// Create issues a new personal API key for the authenticated user.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		h.res.WriteError(w, r, apperr.Unauthorized(CodeUnauthorized, "unauthorized"))
		return
	}

	req, err := httpx.BindJSON[CreateRequest](w, r)
	if err != nil {
		h.res.WriteError(w, r, err)
		return
	}

	callerPerms, err := h.perms.ListUserPermissionCodes(r.Context(), principal.UserID)
	if err != nil {
		h.res.WriteError(w, r, err)
		return
	}

	resp, err := h.service.Create(r.Context(), principal.UserID, callerPerms, req)
	if err != nil {
		h.res.WriteError(w, r, err)
		return
	}
	httpx.Created(w, resp)
}

// Revoke soft-revokes an API key owned by the authenticated user.
func (h *Handler) Revoke(w http.ResponseWriter, r *http.Request) {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		h.res.WriteError(w, r, apperr.Unauthorized(CodeUnauthorized, "unauthorized"))
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.res.WriteError(w, r, apperr.BadRequest(apperr.CodeValidationFailed, "invalid api key id"))
		return
	}

	if err := h.service.Revoke(r.Context(), id, principal.UserID); err != nil {
		h.res.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
