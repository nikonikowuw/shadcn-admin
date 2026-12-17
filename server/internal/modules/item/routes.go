package item

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts authenticated CRUD endpoints under /items.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/items", func(r chi.Router) {
		r.Use(h.authMW)
		r.Get("/", h.res.Wrap(h.List))
		r.Post("/", h.res.Wrap(h.Create))
		r.Post("/batch-delete", h.res.Wrap(h.BatchDelete))
		r.Post("/batch-status", h.res.Wrap(h.BatchUpdateStatus))
		r.Get("/{id}", h.res.Wrap(h.Get))
		r.Patch("/{id}", h.res.Wrap(h.Update))
		r.Delete("/{id}", h.res.Wrap(h.Delete))
	})
}
