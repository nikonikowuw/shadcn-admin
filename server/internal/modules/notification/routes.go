package notification

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts user-scoped notification endpoints and announcement endpoints.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/notifications", func(r chi.Router) {
		r.Use(h.authMW)
		r.Get("/", h.res.Wrap(h.ListNotifications))
		r.Get("/unread-count", h.res.Wrap(h.UnreadCount))
		r.Get("/events", h.StreamEvents)
		r.Post("/read-all", h.res.Wrap(h.MarkAllRead))
		r.Patch("/{id}/read", h.res.Wrap(h.MarkNotificationRead))
		r.Delete("/{id}", h.res.Wrap(h.DeleteNotification))
	})

	r.Route("/announcements", func(r chi.Router) {
		r.Use(h.authMW)
		// Any authenticated user can read and dismiss active announcements.
		r.Get("/active", h.res.Wrap(h.ListActiveAnnouncements))
		r.Patch("/{id}/read", h.res.Wrap(h.MarkAnnouncementRead))

		r.With(h.permMW(PermAnnouncementRead)).Get("/", h.res.Wrap(h.ListAnnouncements))
		r.With(h.permMW(PermAnnouncementCreate)).Post("/", h.res.Wrap(h.CreateAnnouncement))
		r.With(h.permMW(PermAnnouncementUpdate)).Post("/batch-status", h.res.Wrap(h.BatchUpdateAnnouncementStatus))
		r.With(h.permMW(PermAnnouncementDelete)).Post("/batch-delete", h.res.Wrap(h.BatchDeleteAnnouncements))
		r.With(h.permMW(PermAnnouncementUpdate)).Put("/{id}", h.res.Wrap(h.UpdateAnnouncement))
		r.With(h.permMW(PermAnnouncementDelete)).Delete("/{id}", h.res.Wrap(h.DeleteAnnouncement))
	})
}
