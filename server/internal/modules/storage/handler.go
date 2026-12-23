package storage

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/security"
)

const (
	multipartOverheadBytes = 1 << 20
	uploadRequestTimeout   = 5 * time.Minute
)

// Handler exposes HTTP endpoints for file uploads, listing, authenticated downloads, and deletion.
type Handler struct {
	svc                  *Service
	res                  *httpx.Responder
	authMW               func(http.Handler) http.Handler
	downloadWriteTimeout time.Duration
	log                  *slog.Logger
}

// NewHandler creates a storage HTTP handler.
func NewHandler(svc *Service, res *httpx.Responder, authMW func(http.Handler) http.Handler, writeTimeout time.Duration, log *slog.Logger) *Handler {
	if log == nil {
		log = slog.Default()
	}
	return &Handler{
		svc:                  svc,
		res:                  res,
		authMW:               authMW,
		downloadWriteTimeout: writeTimeout,
		log:                  log,
	}
}

// Upload handles POST /api/v1/files using streaming multipart parsing to avoid full-file RAM buffering.
func (h *Handler) Upload(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}

	deadline := time.Now().Add(uploadRequestTimeout)
	controller := http.NewResponseController(w)
	if err := controller.SetReadDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		h.log.WarnContext(r.Context(), "set upload read deadline failed", slog.Any("error", err))
	}
	if err := controller.SetWriteDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		h.log.WarnContext(r.Context(), "set upload write deadline failed", slog.Any("error", err))
	}
	uploadCtx, cancel := context.WithTimeout(r.Context(), uploadRequestTimeout)
	defer cancel()
	r = r.WithContext(uploadCtx)

	category := normalizeCategory(r.URL.Query().Get("category"))
	if category != "" && category != CategoryAttachment {
		return errFileInvalidCategory()
	}
	if strings.TrimSpace(r.URL.Query().Get("visibility")) != "" {
		return errFileInvalidVisibility()
	}
	bizType := strings.TrimSpace(r.URL.Query().Get("biz_type"))
	bizID := strings.TrimSpace(r.URL.Query().Get("biz_id"))

	var maxBody int64
	if pol, exists := h.svc.PolicyForContext(uploadCtx, CategoryAttachment); exists {
		maxBody = pol.MaxBytes + multipartOverheadBytes
	} else {
		maxBody = h.svc.MaxUploadBytesContext(uploadCtx) + multipartOverheadBytes
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)

	mr, err := r.MultipartReader()
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return errFileTooLarge()
		}
		return errFileInvalidMultipart(err)
	}

	var uploaded *FileDTO
	accepted := false
	defer func(ctx context.Context) {
		if uploaded != nil && !accepted {
			h.svc.SoftDeleteByIDBestEffort(context.WithoutCancel(ctx), uploaded.ID)
		}
	}(uploadCtx)
	for {
		part, nextErr := mr.NextPart()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			var maxErr *http.MaxBytesError
			if errors.As(nextErr, &maxErr) {
				return errFileTooLarge()
			}
			return errFileInvalidMultipart(nextErr)
		}

		field := part.FormName()
		if uploaded != nil {
			switch field {
			case "file", "category", "visibility", "biz_type", "biz_id":
				if closeErr := part.Close(); closeErr != nil {
					h.log.DebugContext(uploadCtx, "close trailing multipart field failed", slog.Any("error", closeErr))
				}
				return errFileInvalidMultipart(errors.New("metadata form fields must precede file field or use query parameters"))
			default:
				if closeErr := part.Close(); closeErr != nil {
					return errFileInvalidMultipart(closeErr)
				}
				continue
			}
		}

		if field == "file" {
			ownerID := principal.UserID
			dto, uploadErr := h.svc.Upload(uploadCtx, &UploadParams{
				Category:     category,
				OriginalName: part.FileName(),
				BizType:      bizType,
				BizID:        bizID,
				UploadedBy:   &ownerID,
			}, part)
			closeErr := part.Close()
			if uploadErr != nil {
				var maxErr *http.MaxBytesError
				if errors.As(uploadErr, &maxErr) {
					return errFileTooLarge()
				}
				return uploadErr
			}
			uploaded = &dto
			if closeErr != nil {
				return errFileInvalidMultipart(closeErr)
			}
			continue
		}

		value, readErr := readSmallFormField(part)
		if closeErr := part.Close(); closeErr != nil && readErr == nil {
			readErr = closeErr
		}
		if readErr != nil {
			return errFileInvalidMultipart(readErr)
		}
		switch field {
		case "category":
			val := normalizeCategory(value)
			if val != "" && val != CategoryAttachment {
				return errFileInvalidCategory()
			}
			if category == "" {
				category = val
			}
		case "visibility":
			return errFileInvalidVisibility()
		case "biz_type":
			if bizType == "" {
				bizType = strings.TrimSpace(value)
			}
		case "biz_id":
			if bizID == "" {
				bizID = strings.TrimSpace(value)
			}
		}
	}

	if uploaded == nil {
		return errFileMissing()
	}

	httpx.Created(w, uploaded)
	accepted = true
	return nil
}

// List handles GET /api/v1/files.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}
	query, err := httpx.BindQuery[ListQuery](r)
	if err != nil {
		return err
	}
	resp, err := h.svc.List(r.Context(), principal.UserID, &query)
	if err != nil {
		return err
	}
	httpx.OK(w, resp)
	return nil
}

// Get handles GET /api/v1/files/{id}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}
	id, err := parseFileID(r)
	if err != nil {
		return err
	}
	dto, err := h.svc.Get(r.Context(), principal.UserID, id)
	if err != nil {
		return err
	}
	httpx.OK(w, dto)
	return nil
}

// Download handles GET /api/v1/files/{id}/download with strict security headers.
func (h *Handler) Download(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}
	id, err := parseFileID(r)
	if err != nil {
		return err
	}
	wantInline := r.URL.Query().Get("inline") == "1" || strings.EqualFold(r.URL.Query().Get("inline"), "true")

	ctx := r.Context()
	dl, err := h.svc.OpenForDownload(ctx, principal.UserID, id, wantInline)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := dl.Reader.Close(); closeErr != nil {
			h.log.DebugContext(ctx, "close download stream failed",
				slog.String("file_id", id.String()),
				slog.Any("error", closeErr),
			)
		}
	}()

	etag := `"` + dl.File.SHA256 + `"`
	if dl.Inline && strings.TrimSpace(r.Header.Get("If-None-Match")) == etag {
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "private, max-age=300")
		w.WriteHeader(http.StatusNotModified)
		return nil
	}

	dispType := "attachment"
	if dl.Inline {
		dispType = "inline"
	}
	disposition := mime.FormatMediaType(dispType, map[string]string{
		"filename": dl.File.OriginalName,
	})
	if disposition == "" {
		disposition = dispType
	}

	var dst io.Writer = w
	stream := downloadWriter{w: w, controller: http.NewResponseController(w), timeout: h.downloadWriteTimeout}
	if deadlineErr := stream.renewDeadline(); deadlineErr == nil {
		dst = &stream
	} else if !errors.Is(deadlineErr, http.ErrNotSupported) {
		return apperr.Internal(deadlineErr)
	}

	w.Header().Set("Content-Type", dl.File.MIMEType)
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("ETag", etag)
	if dl.Inline {
		// Files are immutable UUID-addressed objects; private caching avoids cross-user leakage on shared proxies.
		w.Header().Set("Cache-Control", "private, max-age=300")
	} else {
		w.Header().Set("Cache-Control", "no-store")
	}
	if dl.File.SizeBytes > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(dl.File.SizeBytes, 10))
	}
	w.WriteHeader(http.StatusOK)
	// 隐藏源的 WriterTo，确保按有限大小分块续期，而非整文件共用一个期限。
	if _, copyErr := io.Copy(dst, struct{ io.Reader }{dl.Reader}); copyErr != nil {
		h.log.DebugContext(r.Context(), "stream file interrupted",
			slog.String("file_id", id.String()),
			slog.Any("error", copyErr),
		)
	}
	return nil
}

type downloadWriter struct {
	w          io.Writer
	controller *http.ResponseController
	timeout    time.Duration
}

func (s *downloadWriter) renewDeadline() error {
	return s.controller.SetWriteDeadline(time.Now().Add(s.timeout))
}

func (s *downloadWriter) Write(p []byte) (int, error) {
	if err := s.renewDeadline(); err != nil {
		return 0, err
	}
	return s.w.Write(p)
}

// BatchDelete handles POST /api/v1/files/batch-delete.
func (h *Handler) BatchDelete(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}
	req, err := httpx.BindJSON[BatchDeleteRequest](w, r)
	if err != nil {
		return err
	}
	resp, err := h.svc.BatchDelete(r.Context(), principal.UserID, &req)
	if err != nil {
		return err
	}
	httpx.OK(w, resp)
	return nil
}

// Delete handles DELETE /api/v1/files/{id}.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) error {
	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "unauthorized")
	}
	id, err := parseFileID(r)
	if err != nil {
		return err
	}
	if err := h.svc.Delete(r.Context(), principal.UserID, id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func parseFileID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, apperr.BadRequest(apperr.CodeValidationFailed, "invalid file id")
	}
	return id, nil
}

func readSmallFormField(part *multipart.Part) (string, error) {
	data, err := io.ReadAll(io.LimitReader(part, 512))
	if err != nil {
		return "", err
	}
	return string(data), nil
}
