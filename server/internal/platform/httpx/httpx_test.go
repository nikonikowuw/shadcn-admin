package httpx_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
)

type sampleCreateReq struct {
	Email string `json:"email" validate:"required,email"`
	Title string `json:"title" validate:"required,min=3"`
}

type sampleListQuery struct {
	Page     int    `form:"page" validate:"omitempty,min=1"`
	PageSize int    `form:"page_size" validate:"omitempty,min=1,max=100"`
	SortBy   string `form:"sort_by"`
}

func newTestResponder(t *testing.T) *httpx.Responder {
	t.Helper()
	cat, err := i18n.NewDefaultCatalog()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return httpx.NewResponder(log, cat)
}

func TestBindJSONSuccessAndValidationDetails(t *testing.T) {
	res := newTestResponder(t)

	h := res.Wrap(func(w http.ResponseWriter, r *http.Request) error {
		req, err := httpx.BindJSON[sampleCreateReq](w, r)
		if err != nil {
			return err
		}
		httpx.Created(w, req)
		return nil
	})

	// Valid payload returns 201 directly without envelope wrapper.
	okReq := httptest.NewRequest(http.MethodPost, "/items", strings.NewReader(`{"email":"a@b.com","title":"hello"}`))
	okRec := httptest.NewRecorder()
	h(okRec, okReq)
	if okRec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", okRec.Code, okRec.Body.String())
	}
	var created sampleCreateReq
	if err := json.Unmarshal(okRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if created.Email != "a@b.com" {
		t.Fatalf("unexpected created payload: %+v", created)
	}

	// Invalid payload returns 422 with localized zh-CN message and field details.
	badReq := httptest.NewRequest(http.MethodPost, "/items", strings.NewReader(`{"email":"bad","title":"a"}`))
	badReq = badReq.WithContext(i18n.WithLocale(badReq.Context(), i18n.LocaleZhCN))
	badRec := httptest.NewRecorder()
	h(badRec, badReq)
	if badRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", badRec.Code)
	}
	var errBody apperr.AppError
	if err := json.Unmarshal(badRec.Body.Bytes(), &errBody); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if errBody.Code != apperr.CodeValidationFailed {
		t.Fatalf("expected %s, got %s", apperr.CodeValidationFailed, errBody.Code)
	}
	if errBody.Message != "请求参数校验失败" {
		t.Fatalf("expected zh-CN validation message, got %q", errBody.Message)
	}
	if len(errBody.Details) != 2 {
		t.Fatalf("expected 2 validation details, got %+v", errBody.Details)
	}
}

func TestBindJSONUnknownFieldRejected(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/items", strings.NewReader(`{"email":"a@b.com","title":"abc","extra":1}`))
	rec := httptest.NewRecorder()
	if _, err := httpx.BindJSON[sampleCreateReq](rec, req); err == nil {
		t.Fatal("expected error for unknown JSON field")
	}
}

func TestBindJSONPayloadTooLarge(t *testing.T) {
	res := newTestResponder(t)
	h := res.Wrap(func(w http.ResponseWriter, r *http.Request) error {
		_, err := httpx.BindJSON[sampleCreateReq](w, r)
		return err
	})

	oversized := `{"email":"a@b.com","title":"` + strings.Repeat("x", 2<<20) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/items", strings.NewReader(oversized))
	req = req.WithContext(i18n.WithLocale(req.Context(), i18n.LocaleZhCN))
	rec := httptest.NewRecorder()
	h(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d: %s", rec.Code, rec.Body.String())
	}
	var errBody apperr.AppError
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if errBody.Code != apperr.CodePayloadTooLarge {
		t.Fatalf("expected %s, got %s", apperr.CodePayloadTooLarge, errBody.Code)
	}
	if errBody.Message != "请求体大小超出限制" {
		t.Fatalf("expected zh-CN payload-too-large message, got %q", errBody.Message)
	}
}

func TestBindQuery(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/items?page=2&page_size=50&sort_by=created_at", nil)
	q, err := httpx.BindQuery[sampleListQuery](req)
	if err != nil {
		t.Fatalf("BindQuery failed: %v", err)
	}
	if q.Page != 2 || q.PageSize != 50 || q.SortBy != "created_at" {
		t.Fatalf("unexpected query: %+v", q)
	}

	badReq := httptest.NewRequest(http.MethodGet, "/items?page_size=500", nil)
	if _, err := httpx.BindQuery[sampleListQuery](badReq); err == nil {
		t.Fatal("expected validation failure for page_size > 100")
	}
}

func TestWriteErrorRedactsInternalErrors(t *testing.T) {
	res := newTestResponder(t)
	h := res.Wrap(func(_ http.ResponseWriter, _ *http.Request) error {
		return errors.New("pq: secret table schema details")
	})

	req := httptest.NewRequest(http.MethodGet, "/boom", nil)
	req = req.WithContext(i18n.WithLocale(req.Context(), i18n.LocaleEnUS))
	rec := httptest.NewRecorder()
	h(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	if bytes.Contains(rec.Body.Bytes(), []byte("secret table")) {
		t.Fatalf("internal error message leaked to response body: %s", rec.Body.String())
	}
	var errBody apperr.AppError
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if errBody.Code != apperr.CodeInternal {
		t.Fatalf("expected INTERNAL_ERROR, got %s", errBody.Code)
	}
}
