package auditlog

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts authenticated RBAC audit log endpoints under /audit-logs.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/audit-logs", func(r chi.Router) {
		r.Use(h.authMW)
		r.With(h.permMW("audit_log:read")).Get("/operations", h.res.Wrap(h.ListOperations))
		r.With(h.permMW("audit_log:read")).Get("/operations/{id}", h.res.Wrap(h.GetOperation))
		r.With(h.permMW("audit_log:read")).Post("/exports", h.res.Wrap(h.CreateOperationExport))
		r.With(h.permMW("audit_log:read")).Get("/logins", h.res.Wrap(h.ListLogins))
		r.With(h.permMW("audit_log:read")).Get("/logins/{id}", h.res.Wrap(h.GetLogin))
	})
}
