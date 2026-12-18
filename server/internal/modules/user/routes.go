package user

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts authenticated RBAC user endpoints under /users.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/users", func(r chi.Router) {
		r.Use(h.authMW)
		r.Get("/", h.res.Wrap(h.List))
		r.Post("/", h.res.Wrap(h.Create))
		r.Patch("/{id}", h.res.Wrap(h.Update))
		r.Delete("/{id}", h.res.Wrap(h.Delete))
		r.Get("/{id}/roles", h.res.Wrap(h.GetRoles))
		r.Put("/{id}/roles", h.res.Wrap(h.SetRoles))
	})
}
