package permission

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts authenticated RBAC permission endpoints under /permissions.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/permissions", func(r chi.Router) {
		r.Use(h.authMW)
		r.With(h.permMW("permission:read")).Get("/tree", h.res.Wrap(h.ListTree))
		r.With(h.permMW("permission:create")).Post("/", h.res.Wrap(h.Create))
		r.With(h.permMW("permission:update")).Patch("/{id}", h.res.Wrap(h.Update))
		r.With(h.permMW("permission:delete")).Delete("/{id}", h.res.Wrap(h.Delete))
	})
}
