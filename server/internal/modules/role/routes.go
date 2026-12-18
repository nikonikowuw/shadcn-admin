package role

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts authenticated RBAC role endpoints under /roles.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/roles", func(r chi.Router) {
		r.Use(h.authMW)
		r.Get("/", h.res.Wrap(h.List))
		r.Post("/", h.res.Wrap(h.Create))
		r.Patch("/{id}", h.res.Wrap(h.Update))
		r.Delete("/{id}", h.res.Wrap(h.Delete))
		r.Get("/{id}/permissions", h.res.Wrap(h.GetPermissions))
		r.Put("/{id}/permissions", h.res.Wrap(h.SetPermissions))
	})
}
