package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"tianshu/server/internal/app"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/middleware"
)

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(_ context.Context) error {
	return s.err
}

func newTestApp(t *testing.T, pinger app.ReadinessPinger) *app.App {
	t.Helper()
	cat, err := i18n.NewDefaultCatalog()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	return app.NewWithDependencies(&app.Dependencies{
		Config:  config.Default(),
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Pinger:  pinger,
		Catalog: cat,
	})
}

func TestHealthzAndReadyz(t *testing.T) {
	a := newTestApp(t, stubPinger{})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected /healthz 200, got %d", rec.Code)
	}
	if rec.Header().Get(middleware.HeaderRequestID) == "" {
		t.Fatal("expected X-Request-ID response header on /healthz")
	}

	readyReq := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	readyRec := httptest.NewRecorder()
	a.Handler().ServeHTTP(readyRec, readyReq)
	if readyRec.Code != http.StatusOK {
		t.Fatalf("expected /readyz 200, got %d", readyRec.Code)
	}

	// Failing pinger returns 503 with redacted message.
	failingApp := newTestApp(t, stubPinger{err: errors.New("dial tcp refused")})
	failRec := httptest.NewRecorder()
	failingApp.Handler().ServeHTTP(failRec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if failRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when readyz fails, got %d", failRec.Code)
	}
}

func TestLocalizedNotFoundError(t *testing.T) {
	a := newTestApp(t, stubPinger{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/does-not-exist", nil)
	req.Header.Set("Accept-Language", "zh-CN")
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	if rec.Header().Get(middleware.HeaderRequestID) == "" {
		t.Fatal("expected X-Request-ID header on error response")
	}

	var body apperr.AppError
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode 404 body: %v", err)
	}
	if body.Code != apperr.CodeNotFound || body.Message != "请求的资源不存在" {
		t.Fatalf("unexpected localized 404 body: %+v", body)
	}
}
