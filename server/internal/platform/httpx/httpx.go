// Package httpx provides pure HTTP response helpers, generic JSON/query binding
// with validator/v10, and centralized error handling with i18n message translation.
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/go-playground/form/v4"
	"github.com/go-playground/validator/v10"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/i18n"
)

const maxJSONBodyBytes = 1 << 20 // 1 MiB

// HandlerFunc is the standard application HTTP handler signature returning a domain error.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

// PaginationMeta summarizes offset pagination counts for list endpoints.
type PaginationMeta struct {
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

var (
	defaultValidator = newValidator()
	queryDecoder     = newFormDecoder()
)

func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		for _, tag := range []string{"json", "form"} {
			name := strings.SplitN(fld.Tag.Get(tag), ",", 2)[0]
			if name != "" && name != "-" {
				return name
			}
		}
		return fld.Name
	})
	return v
}

func newFormDecoder() *form.Decoder {
	d := form.NewDecoder()
	d.SetTagName("form")
	return d
}

// Responder centralizes error logging, 5xx redaction, and Accept-Language error translation.
type Responder struct {
	log     *slog.Logger
	catalog *i18n.Catalog
}

// NewResponder creates a Responder backed by log and catalog.
func NewResponder(log *slog.Logger, catalog *i18n.Catalog) *Responder {
	if log == nil {
		log = slog.Default()
	}
	return &Responder{
		log:     log,
		catalog: catalog,
	}
}

// Wrap adapts an error-returning HandlerFunc into a standard http.HandlerFunc.
func (res *Responder) Wrap(h HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			res.WriteError(w, r, err)
		}
	}
}

// WriteError logs err at the appropriate level, redacts 5xx/unknown causes,
// localizes the response message, and writes the pure HTTP error payload.
func (res *Responder) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	ctx := r.Context()
	locale := i18n.LocaleFromContext(ctx)

	appErr, ok := apperr.As(err)
	if !ok {
		appErr = apperr.Internal(err)
	}

	status := appErr.HTTPStatus
	if status < 400 || status > 599 {
		status = http.StatusInternalServerError
	}

	if status >= http.StatusInternalServerError {
		code := apperr.CodeInternal
		fallback := "internal server error"
		outStatus := http.StatusInternalServerError
		if status == http.StatusServiceUnavailable {
			code = apperr.CodeServiceUnavailable
			fallback = "service temporarily unavailable"
			outStatus = http.StatusServiceUnavailable
		}

		res.log.ErrorContext(ctx, "request failed with server error",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", outStatus),
			slog.String("code", code),
			slog.Any("error", err),
		)
		payload := apperr.AppError{
			Code:    code,
			Message: res.catalog.Translate(locale, code, fallback),
		}
		writeJSONWithLogger(w, outStatus, payload, func(encodeErr error) {
			res.log.WarnContext(ctx, "write json response failed", slog.Any("error", encodeErr))
		})
		return
	}

	res.log.WarnContext(ctx, "request failed with client error",
		slog.String("method", r.Method),
		slog.String("path", r.URL.Path),
		slog.Int("status", status),
		slog.String("code", appErr.Code),
	)

	payload := apperr.AppError{
		Code:    appErr.Code,
		Message: res.catalog.Translate(locale, appErr.Code, appErr.Message),
		Details: appErr.Details,
	}
	writeJSONWithLogger(w, status, payload, func(encodeErr error) {
		res.log.WarnContext(ctx, "write json response failed", slog.Any("error", encodeErr))
	})
}

// JSON writes a JSON response body with status.
func JSON(w http.ResponseWriter, status int, payload any) {
	writeJSONWithLogger(w, status, payload, func(encodeErr error) {
		slog.Warn("write json response failed", slog.Any("error", encodeErr))
	})
}

func writeJSONWithLogger(w http.ResponseWriter, status int, payload any, onErr func(error)) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(payload); err != nil && onErr != nil {
		onErr(err)
	}
}

// OK writes a 200 OK JSON response.
func OK(w http.ResponseWriter, payload any) {
	JSON(w, http.StatusOK, payload)
}

// Created writes a 201 Created JSON response.
func Created(w http.ResponseWriter, payload any) {
	JSON(w, http.StatusCreated, payload)
}

// NoContent writes a 204 No Content response with no body.
func NoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

// BindJSON enforces a body size cap, decodes a strict single JSON payload into T,
// and validates struct tags using validator/v10.
func BindJSON[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var dst T
	if r.Body == nil {
		return dst, apperr.BadRequest(apperr.CodeBadRequest, "request body is required")
	}

	limited := http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(limited)
	dec.DisallowUnknownFields()

	if err := dec.Decode(&dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return dst, apperr.New(http.StatusRequestEntityTooLarge, apperr.CodePayloadTooLarge, "request body exceeds size limit")
		}
		return dst, apperr.BadRequest(apperr.CodeBadRequest, "invalid JSON payload").WithCause(err)
	}

	// Reject trailing tokens after the primary JSON value.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return dst, apperr.BadRequest(apperr.CodeBadRequest, "request body must contain a single JSON object")
	}

	if err := validateStruct(dst); err != nil {
		return dst, err
	}
	return dst, nil
}

// BindQuery decodes URL query parameters into T and validates struct tags using validator/v10.
func BindQuery[T any](r *http.Request) (T, error) {
	var dst T
	if err := queryDecoder.Decode(&dst, r.URL.Query()); err != nil {
		return dst, apperr.BadRequest(apperr.CodeBadRequest, "invalid query parameters").WithCause(err)
	}
	if err := validateStruct(dst); err != nil {
		return dst, err
	}
	return dst, nil
}

func validateStruct(v any) error {
	err := defaultValidator.Struct(v)
	if err == nil {
		return nil
	}

	var valErrs validator.ValidationErrors
	if !errors.As(err, &valErrs) {
		return apperr.BadRequest(apperr.CodeBadRequest, "invalid request payload").WithCause(err)
	}

	details := make([]apperr.FieldDetail, 0, len(valErrs))
	for _, fe := range valErrs {
		details = append(details, apperr.FieldDetail{
			Field: fe.Field(),
			Tag:   fe.Tag(),
			Param: fe.Param(),
		})
	}
	return apperr.ValidationFailed(details)
}

// TruncateUTF8 replaces invalid UTF-8 sequences and trims s to at most maxBytes
// without splitting a multi-byte rune, preventing PostgreSQL encoding errors (22021).
func TruncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	s = strings.ToValidUTF8(s, "\ufffd")
	if len(s) <= maxBytes {
		return s
	}
	i := maxBytes
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i]
}
