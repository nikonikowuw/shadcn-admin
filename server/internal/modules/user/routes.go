package user

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts authenticated RBAC user endpoints under /users.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/users", func(r chi.Router) {
		r.Use(h.authMW)
		r.With(h.permMW("user:read")).Get("/", h.res.Wrap(h.List))
		r.With(h.permMW("user:create")).Post("/", h.res.Wrap(h.Create))
		r.With(h.permMW("user:update")).Patch("/{id}", h.res.Wrap(h.Update))
		r.With(h.permMW("user:update")).Put("/{id}/password", h.res.Wrap(h.ResetPassword))
		r.With(h.permMW("user:update")).Delete("/{id}/sessions", h.res.Wrap(h.RevokeSessions))
		r.With(h.permMW("user:delete")).Delete("/{id}", h.res.Wrap(h.Delete))
		r.With(h.permMW("user:read")).Get("/{id}/roles", h.res.Wrap(h.GetRoles))
		r.With(h.permMW("user:assign")).Put("/{id}/roles", h.res.Wrap(h.SetRoles))
	})
}
