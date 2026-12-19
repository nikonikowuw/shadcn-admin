package permission

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
)

// Handler serves permission HTTP endpoints.
type Handler struct {
	svc       *Service
	res       *httpx.Responder
	authMW    func(http.Handler) http.Handler
	permMW    func(string) func(http.Handler) http.Handler
	permAnyMW func(...string) func(http.Handler) http.Handler
}

// NewHandler constructs a permission HTTP handler.
func NewHandler(svc *Service, res *httpx.Responder, authMW func(http.Handler) http.Handler, permMW func(string) func(http.Handler) http.Handler, permAnyMW func(...string) func(http.Handler) http.Handler) *Handler {
	return &Handler{
		svc:       svc,
		res:       res,
		authMW:    authMW,
		permMW:    permMW,
		permAnyMW: permAnyMW,
	}
}

// ListTree handles GET /api/v1/permissions/tree.
func (h *Handler) ListTree(w http.ResponseWriter, r *http.Request) error {
	tree, err := h.svc.ListTree(r.Context())
	if err != nil {
		return err
	}
	if tree == nil {
		tree = []*Node{}
	}
	httpx.OK(w, TreeResponse{Items: tree})
	return nil
}

// Create handles POST /api/v1/permissions.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) error {
	req, err := httpx.BindJSON[CreateRequest](w, r)
	if err != nil {
		return err
	}
	p, err := h.svc.Create(r.Context(), &req)
	if err != nil {
		return err
	}
	httpx.Created(w, p)
	return nil
}

// Update handles PATCH /api/v1/permissions/{id}.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}
	req, err := httpx.BindJSON[UpdateRequest](w, r)
	if err != nil {
		return err
	}
	p, err := h.svc.Update(r.Context(), id, &req)
	if err != nil {
		return err
	}
	httpx.OK(w, p)
	return nil
}

// Delete handles DELETE /api/v1/permissions/{id}.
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
