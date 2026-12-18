package auth

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts all authentication and profile endpoints under /auth.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/auth", func(r chi.Router) {
		r.Post("/register", h.res.Wrap(h.Register))
		r.Post("/login", h.res.Wrap(h.Login))
		r.Get("/setup-status", h.res.Wrap(h.SetupStatus))
		r.Post("/setup", h.res.Wrap(h.Setup))

		// Cookie-authenticated state-changing endpoints require Origin/Sec-Fetch-Site CSRF verification.
		r.Group(func(r chi.Router) {
			if h.originCSRF != nil {
				r.Use(h.originCSRF)
			}
			r.Post("/refresh", h.res.Wrap(h.Refresh))
			r.Post("/logout", h.res.Wrap(h.Logout))
		})

		// Authenticated profile endpoints.
		r.Group(func(r chi.Router) {
			r.Use(h.authMW)
			r.Get("/me", h.res.Wrap(h.Me))
			r.Patch("/me", h.res.Wrap(h.UpdateMe))
			r.Put("/me/password", h.res.Wrap(h.ChangePassword))
		})
	})
}
