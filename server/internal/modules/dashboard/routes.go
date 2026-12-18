package dashboard

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts authenticated system overview endpoints under /dashboard.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/dashboard", func(r chi.Router) {
		r.Use(h.authMW)
		r.With(h.permAnyMW("user:read", "audit_log:read")).Get("/overview", h.res.Wrap(h.Overview))
	})
}
