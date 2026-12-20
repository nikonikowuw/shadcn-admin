package sysconfig

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts dynamic system parameter endpoints under /configs
// and reusable enum dictionary endpoints under /dicts.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/configs", func(r chi.Router) {
		r.Get("/public", h.res.Wrap(h.ListPublicConfigs))
		r.Get("/public/logo", h.res.Wrap(h.GetSiteLogo))
		r.Group(func(r chi.Router) {
			r.Use(h.authMW)
			r.With(h.permMW("config:read")).Get("/", h.res.Wrap(h.ListConfigs))
			r.With(h.permMW("config:read")).Get("/groups", h.res.Wrap(h.ListConfigGroups))
			r.With(h.permMW("config:create")).Post("/", h.res.Wrap(h.CreateConfig))
			r.With(h.permMW("config:update")).Put("/batch", h.res.Wrap(h.BatchUpsertConfigs))
			r.With(h.permMW("config:update")).Post("/site-logo", h.res.Wrap(h.UploadSiteLogo))
			r.With(h.permMW("config:update")).Delete("/site-logo", h.res.Wrap(h.DeleteSiteLogo))
			r.With(h.permMW("config:update")).Patch("/{id}", h.res.Wrap(h.UpdateConfig))
			r.With(h.permMW("config:delete")).Delete("/{id}", h.res.Wrap(h.DeleteConfig))
		})
	})

	r.Route("/dicts", func(r chi.Router) {
		r.Use(h.authMW)
		// Any authenticated client may look up active enum options for dropdowns/badges.
		r.Get("/lookup/{code}", h.res.Wrap(h.LookupDictItems))
		r.With(h.permMW("dict:read")).Get("/types", h.res.Wrap(h.ListDictTypes))
		r.With(h.permMW("dict:create")).Post("/types", h.res.Wrap(h.CreateDictType))
		r.With(h.permMW("dict:update")).Patch("/types/{id}", h.res.Wrap(h.UpdateDictType))
		r.With(h.permMW("dict:delete")).Delete("/types/{id}", h.res.Wrap(h.DeleteDictType))
		r.With(h.permMW("dict:read")).Get("/types/{typeId}/items", h.res.Wrap(h.ListDictItems))
		r.With(h.permMW("dict:create")).Post("/types/{typeId}/items", h.res.Wrap(h.CreateDictItem))
		r.With(h.permMW("dict:update")).Patch("/items/{id}", h.res.Wrap(h.UpdateDictItem))
		r.With(h.permMW("dict:delete")).Delete("/items/{id}", h.res.Wrap(h.DeleteDictItem))
	})
}
