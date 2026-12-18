package permission

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts authenticated RBAC permission endpoints under /permissions.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/permissions", func(r chi.Router) {
		r.Use(h.authMW)
		r.Get("/tree", h.res.Wrap(h.ListTree))
		r.Post("/", h.res.Wrap(h.Create))
		r.Patch("/{id}", h.res.Wrap(h.Update))
		r.Delete("/{id}", h.res.Wrap(h.Delete))
	})
}
