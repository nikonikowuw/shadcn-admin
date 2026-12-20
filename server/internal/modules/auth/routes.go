package auth

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts all authentication and profile endpoints under /auth.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/auth", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			if h.authRateLimiter != nil {
				r.Use(h.authRateLimiter)
			}
			r.Post("/register", h.res.Wrap(h.Register))
			r.Post("/login", h.res.Wrap(h.Login))
			r.Post("/setup", h.res.Wrap(h.Setup))
		})
		r.Get("/setup-status", h.res.Wrap(h.SetupStatus))

		// Cookie-authenticated state-changing endpoints require Origin/Sec-Fetch-Site CSRF verification.
		r.Group(func(r chi.Router) {
			if h.originCSRF != nil {
				r.Use(h.originCSRF)
			}
			r.Post("/refresh", h.res.Wrap(h.Refresh))
			r.Post("/logout", h.res.Wrap(h.Logout))
		})

		// Authenticated profile and active session endpoints.
		r.Group(func(r chi.Router) {
			r.Use(h.authMW)
			r.Get("/me", h.res.Wrap(h.Me))
			r.Patch("/me", h.res.Wrap(h.UpdateMe))
			r.Post("/me/avatar", h.res.Wrap(h.UploadAvatar))
			r.Delete("/me/avatar", h.res.Wrap(h.DeleteAvatar))
			r.Put("/me/password", h.res.Wrap(h.ChangePassword))
			r.Get("/sessions", h.res.Wrap(h.ListSessions))
			r.Delete("/sessions", h.res.Wrap(h.RevokeSessions))
			r.Delete("/sessions/{id}", h.res.Wrap(h.RevokeSession))
		})
	})
}
