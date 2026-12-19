package apikey

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts authenticated personal API key endpoints under /api-keys.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/api-keys", func(r chi.Router) {
		r.Use(h.authMW)
		r.Get("/", h.res.Wrap(h.List))
		r.Post("/", h.res.Wrap(h.Create))
		r.Delete("/{id}", h.res.Wrap(h.Revoke))
	})
}
