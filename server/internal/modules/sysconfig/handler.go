package sysconfig

import (
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/security"
)

const logoMultipartOverheadBytes = 1 << 20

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

// GetSiteLogo handles GET /api/v1/configs/public/logo and streams the active custom site logo
// with strict image-only security headers and immutable caching for versioned URLs.
func (h *Handler) GetSiteLogo(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	meta, err := h.svc.GetSiteLogoMeta(ctx)
	if err != nil {
		return err
	}

	etag := `"` + meta.SHA256 + `"`
	cacheControl := "public, max-age=60, must-revalidate"
	if strings.TrimSpace(r.URL.Query().Get("v")) == meta.FileID.String() {
		cacheControl = "public, max-age=31536000, immutable"
	}

	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}

	stream, err := h.svc.OpenSiteLogoByID(ctx, meta.FileID)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := stream.Reader.Close(); closeErr != nil {
			slog.Default().DebugContext(ctx, "close site logo stream failed",
				slog.String("file_id", stream.FileID.String()),
				slog.Any("error", closeErr),
			)
		}
	}()

	disposition := mime.FormatMediaType("inline", map[string]string{
		"filename": stream.OriginalName,
	})
	if disposition == "" {
		disposition = "inline"
	}
	w.Header().Set("Content-Type", stream.MIMEType)
	w.Header().Set("Content-Disposition", disposition)
	if stream.SizeBytes > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(stream.SizeBytes, 10))
	}
	w.WriteHeader(http.StatusOK)
	if _, copyErr := io.Copy(w, stream.Reader); copyErr != nil {
		slog.Default().DebugContext(ctx, "stream site logo interrupted",
			slog.String("file_id", stream.FileID.String()),
			slog.Any("error", copyErr),
		)
	}
	return nil
}

// UploadSiteLogo handles POST /api/v1/configs/site-logo using streaming multipart parsing.
func (h *Handler) UploadSiteLogo(w http.ResponseWriter, r *http.Request) error {
	p, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	maxLogo := h.svc.MaxLogoBytes(r.Context())
	if maxLogo <= 0 {
		maxLogo = 2 << 20
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxLogo+logoMultipartOverheadBytes)

	mr, err := r.MultipartReader()
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return errSiteLogoTooLarge()
		}
		return errSiteLogoInvalidMultipart(err)
	}

	for {
		part, nextErr := mr.NextPart()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			var maxErr *http.MaxBytesError
			if errors.As(nextErr, &maxErr) {
				return errSiteLogoTooLarge()
			}
			return errSiteLogoInvalidMultipart(nextErr)
		}
		if part.FormName() != "file" {
			if closeErr := part.Close(); closeErr != nil {
				return errSiteLogoInvalidMultipart(closeErr)
			}
			continue
		}
		resp, uploadErr := h.svc.UploadSiteLogo(r.Context(), p.UserID, part.FileName(), part)
		if closeErr := part.Close(); closeErr != nil && uploadErr == nil {
			slog.Default().DebugContext(r.Context(), "close multipart logo part after commit failed",
				slog.Any("error", closeErr),
			)
		}
		if uploadErr != nil {
			var maxErr *http.MaxBytesError
			if errors.As(uploadErr, &maxErr) {
				return errSiteLogoTooLarge()
			}
			return uploadErr
		}
		httpx.OK(w, resp)
		return nil
	}
	return errSiteLogoMissing()
}

// DeleteSiteLogo handles DELETE /api/v1/configs/site-logo and restores the built-in default logo.
func (h *Handler) DeleteSiteLogo(w http.ResponseWriter, r *http.Request) error {
	resp, err := h.svc.DeleteSiteLogo(r.Context())
	if err != nil {
		return err
	}
	httpx.OK(w, resp)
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
