package sysconfig

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
)

// Handler serves dynamic system parameter and dictionary HTTP endpoints.
type Handler struct {
	svc    *Service
	res    *httpx.Responder
	authMW func(http.Handler) http.Handler
	permMW func(string) func(http.Handler) http.Handler
}

// NewHandler constructs a sysconfig HTTP handler.
func NewHandler(svc *Service, res *httpx.Responder, authMW func(http.Handler) http.Handler, permMW func(string) func(http.Handler) http.Handler) *Handler {
	return &Handler{
		svc:    svc,
		res:    res,
		authMW: authMW,
		permMW: permMW,
	}
}

// ListPublicConfigs handles GET /api/v1/configs/public with ETag validation.
func (h *Handler) ListPublicConfigs(w http.ResponseWriter, r *http.Request) error {
	items, etag, err := h.svc.ListPublicConfigsCached(r.Context())
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", etag)
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	if items == nil {
		items = []PublicConfigDTO{}
	}
	httpx.OK(w, PublicConfigListResponse{Items: items})
	return nil
}

// ListConfigGroups handles GET /api/v1/configs/groups.
func (h *Handler) ListConfigGroups(w http.ResponseWriter, r *http.Request) error {
	groups, err := h.svc.ListConfigGroups(r.Context())
	if err != nil {
		return err
	}
	if groups == nil {
		groups = []string{}
	}
	httpx.OK(w, ConfigGroupListResponse{Items: groups})
	return nil
}

func etagMatches(ifNoneMatch, etag string) bool {
	if ifNoneMatch == "" || etag == "" {
		return false
	}
	target := strings.TrimPrefix(strings.TrimSpace(etag), "W/")
	for _, candidate := range strings.Split(ifNoneMatch, ",") {
		tag := strings.TrimSpace(candidate)
		if tag == "*" || strings.TrimPrefix(tag, "W/") == target {
			return true
		}
	}
	return false
}

// ListConfigs handles GET /api/v1/configs.
func (h *Handler) ListConfigs(w http.ResponseWriter, r *http.Request) error {
	q, err := httpx.BindQuery[ListConfigsQuery](r)
	if err != nil {
		return err
	}
	items, err := h.svc.ListConfigs(r.Context(), q.Group, q.Search)
	if err != nil {
		return err
	}
	if items == nil {
		items = []ConfigDTO{}
	}
	httpx.OK(w, ConfigListResponse{Items: items})
	return nil
}

// CreateConfig handles POST /api/v1/configs.
func (h *Handler) CreateConfig(w http.ResponseWriter, r *http.Request) error {
	req, err := httpx.BindJSON[CreateConfigRequest](w, r)
	if err != nil {
		return err
	}
	created, err := h.svc.CreateConfig(r.Context(), &req)
	if err != nil {
		return err
	}
	httpx.Created(w, created)
	return nil
}

// UpdateConfig handles PATCH /api/v1/configs/{id}.
func (h *Handler) UpdateConfig(w http.ResponseWriter, r *http.Request) error {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	req, err := httpx.BindJSON[UpdateConfigRequest](w, r)
	if err != nil {
		return err
	}
	updated, err := h.svc.UpdateConfig(r.Context(), id, &req)
	if err != nil {
		return err
	}
	httpx.OK(w, updated)
	return nil
}

// BatchUpsertConfigs handles PUT /api/v1/configs/batch.
func (h *Handler) BatchUpsertConfigs(w http.ResponseWriter, r *http.Request) error {
	req, err := httpx.BindJSON[BatchUpsertConfigsRequest](w, r)
	if err != nil {
		return err
	}
	items, err := h.svc.BatchUpsertConfigs(r.Context(), &req)
	if err != nil {
		return err
	}
	httpx.OK(w, ConfigListResponse{Items: items})
	return nil
}

// DeleteConfig handles DELETE /api/v1/configs/{id}.
func (h *Handler) DeleteConfig(w http.ResponseWriter, r *http.Request) error {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	if err := h.svc.DeleteConfig(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// LookupDictItems handles GET /api/v1/dicts/lookup/{code}.
func (h *Handler) LookupDictItems(w http.ResponseWriter, r *http.Request) error {
	code := chi.URLParam(r, "code")
	items, err := h.svc.LookupActiveDictItems(r.Context(), code)
	if err != nil {
		return err
	}
	if items == nil {
		items = []DictLookupItemDTO{}
	}
	httpx.OK(w, DictLookupItemListResponse{Items: items})
	return nil
}

// ListDictTypes handles GET /api/v1/dicts/types.
func (h *Handler) ListDictTypes(w http.ResponseWriter, r *http.Request) error {
	q, err := httpx.BindQuery[ListDictTypesQuery](r)
	if err != nil {
		return err
	}
	items, err := h.svc.ListDictTypes(r.Context(), q.Search, q.Status)
	if err != nil {
		return err
	}
	if items == nil {
		items = []DictTypeDTO{}
	}
	httpx.OK(w, DictTypeListResponse{Items: items})
	return nil
}

// CreateDictType handles POST /api/v1/dicts/types.
func (h *Handler) CreateDictType(w http.ResponseWriter, r *http.Request) error {
	req, err := httpx.BindJSON[CreateDictTypeRequest](w, r)
	if err != nil {
		return err
	}
	created, err := h.svc.CreateDictType(r.Context(), req)
	if err != nil {
		return err
	}
	httpx.Created(w, created)
	return nil
}

// UpdateDictType handles PATCH /api/v1/dicts/types/{id}.
func (h *Handler) UpdateDictType(w http.ResponseWriter, r *http.Request) error {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	req, err := httpx.BindJSON[UpdateDictTypeRequest](w, r)
	if err != nil {
		return err
	}
	updated, err := h.svc.UpdateDictType(r.Context(), id, req)
	if err != nil {
		return err
	}
	httpx.OK(w, updated)
	return nil
}

// DeleteDictType handles DELETE /api/v1/dicts/types/{id}.
func (h *Handler) DeleteDictType(w http.ResponseWriter, r *http.Request) error {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	if err := h.svc.DeleteDictType(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// ListDictItems handles GET /api/v1/dicts/types/{typeId}/items.
func (h *Handler) ListDictItems(w http.ResponseWriter, r *http.Request) error {
	typeID, err := parseUUIDParam(r, "typeId")
	if err != nil {
		return err
	}
	items, err := h.svc.ListDictItemsByType(r.Context(), typeID)
	if err != nil {
		return err
	}
	if items == nil {
		items = []DictItemDTO{}
	}
	httpx.OK(w, DictItemListResponse{Items: items})
	return nil
}

// CreateDictItem handles POST /api/v1/dicts/types/{typeId}/items.
func (h *Handler) CreateDictItem(w http.ResponseWriter, r *http.Request) error {
	typeID, err := parseUUIDParam(r, "typeId")
	if err != nil {
		return err
	}
	req, err := httpx.BindJSON[CreateDictItemRequest](w, r)
	if err != nil {
		return err
	}
	created, err := h.svc.CreateDictItem(r.Context(), typeID, &req)
	if err != nil {
		return err
	}
	httpx.Created(w, created)
	return nil
}

// UpdateDictItem handles PATCH /api/v1/dicts/items/{id}.
func (h *Handler) UpdateDictItem(w http.ResponseWriter, r *http.Request) error {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	req, err := httpx.BindJSON[UpdateDictItemRequest](w, r)
	if err != nil {
		return err
	}
	updated, err := h.svc.UpdateDictItem(r.Context(), id, &req)
	if err != nil {
		return err
	}
	httpx.OK(w, updated)
	return nil
}

// DeleteDictItem handles DELETE /api/v1/dicts/items/{id}.
func (h *Handler) DeleteDictItem(w http.ResponseWriter, r *http.Request) error {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	if err := h.svc.DeleteDictItem(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func parseUUIDParam(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, apperr.ValidationFailed([]apperr.FieldDetail{{Field: name, Tag: "uuid"}})
	}
	return id, nil
}
