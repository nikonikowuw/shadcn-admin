package permission

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts authenticated RBAC permission endpoints under /permissions.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/permissions", func(r chi.Router) {
		r.Use(h.authMW)
		// The role assignment UI also reads the permission tree, so role read/assign holders may list it.
		r.With(h.permAnyMW("permission:read", "role:read", "role:assign")).Get("/tree", h.res.Wrap(h.ListTree))
		r.With(h.permMW("permission:create")).Post("/", h.res.Wrap(h.Create))
		r.With(h.permMW("permission:update")).Patch("/{id}", h.res.Wrap(h.Update))
		r.With(h.permMW("permission:delete")).Delete("/{id}", h.res.Wrap(h.Delete))
	})
}
