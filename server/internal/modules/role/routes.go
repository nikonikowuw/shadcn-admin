package role

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts authenticated RBAC role endpoints under /roles.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/roles", func(r chi.Router) {
		r.Use(h.authMW)
		r.With(h.permMW("role:read")).Get("/", h.res.Wrap(h.List))
		r.With(h.permMW("role:create")).Post("/", h.res.Wrap(h.Create))
		r.With(h.permMW("role:update")).Patch("/{id}", h.res.Wrap(h.Update))
		r.With(h.permMW("role:delete")).Delete("/{id}", h.res.Wrap(h.Delete))
		r.With(h.permMW("role:read")).Get("/{id}/permissions", h.res.Wrap(h.GetPermissions))
		r.With(h.permMW("role:assign")).Put("/{id}/permissions", h.res.Wrap(h.SetPermissions))
	})
}
