package asynctask

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts authenticated task center REST and SSE endpoints under /tasks.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/tasks", func(r chi.Router) {
		r.Use(h.authMW)
		r.Get("/", h.res.Wrap(h.List))
		r.Get("/events", h.StreamEvents)
		r.Get("/{id}", h.res.Wrap(h.Get))
		r.Post("/{id}/cancel", h.res.Wrap(h.Cancel))
		r.Post("/{id}/retry", h.res.Wrap(h.Retry))
		r.Get("/{id}/artifact", h.res.Wrap(h.DownloadArtifact))
	})
}
