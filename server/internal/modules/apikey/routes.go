package apikey

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts authenticated personal API key endpoints under /api-keys.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/api-keys", func(r chi.Router) {
		r.Use(h.authMW)
		r.Get("/", h.List)
		r.Post("/", h.Create)
		r.Delete("/{id}", h.Revoke)
	})
}
