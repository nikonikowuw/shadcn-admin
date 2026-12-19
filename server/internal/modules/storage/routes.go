package storage

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts authenticated file storage endpoints under /files.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/files", func(r chi.Router) {
		r.Use(h.authMW)
		r.Post("/", h.res.Wrap(h.Upload))
		r.Post("/batch-delete", h.res.Wrap(h.BatchDelete))
		r.Get("/", h.res.Wrap(h.List))
		r.Get("/{id}", h.res.Wrap(h.Get))
		r.Get("/{id}/download", h.res.Wrap(h.Download))
		r.Delete("/{id}", h.res.Wrap(h.Delete))
	})
}
