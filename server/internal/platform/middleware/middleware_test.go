package middleware_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/logger"
	"tianshu/server/internal/platform/middleware"
)

func newTestResponder(t *testing.T) (*slog.Logger, *httpx.Responder) {
	t.Helper()
	cat, err := i18n.NewDefaultCatalog()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return log, httpx.NewResponder(log, cat)
}

func TestRequestIDAndLocale(t *testing.T) {
	var gotID, gotLocale string
	h := middleware.RequestID(middleware.Locale(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID = logger.RequestIDFromContext(r.Context())
		gotLocale = i18n.LocaleFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})))

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if gotID == "" {
		t.Fatal("expected generated request ID in context")
	}
	if rec.Header().Get(middleware.HeaderRequestID) != gotID {
		t.Fatalf("expected X-Request-ID header %q, got %q", gotID, rec.Header().Get(middleware.HeaderRequestID))
	}
	if gotLocale != i18n.LocaleZhCN {
		t.Fatalf("expected locale zh-CN, got %q", gotLocale)
	}

	// Unsafe incoming request ID must be rejected and replaced.
	badReq := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	badReq.Header.Set(middleware.HeaderRequestID, "bad\nid with spaces")
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badReq)
	if badRec.Header().Get(middleware.HeaderRequestID) == "bad\nid with spaces" {
		t.Fatal("unsafe X-Request-ID header must not be echoed")
	}
}

func TestRecoverRedactsPanic(t *testing.T) {
	log, res := newTestResponder(t)
	h := middleware.Locale(middleware.Recover(log, res)(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		panic("unexpected nil pointer")
	})))

	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	req.Header.Set("Accept-Language", "zh-CN")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	var body apperr.AppError
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if body.Code != apperr.CodeInternal || body.Message != "服务器内部错误，请稍后再试" {
		t.Fatalf("unexpected panic response: %+v", body)
	}
}

func TestOriginCSRF(t *testing.T) {
	_, res := newTestResponder(t)
	h := middleware.OriginCSRF([]string{"http://localhost:5173"}, res)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Cross-site Sec-Fetch-Site must be blocked.
	reqCross := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	reqCross.Header.Set("Sec-Fetch-Site", "cross-site")
	recCross := httptest.NewRecorder()
	h.ServeHTTP(recCross, reqCross)
	if recCross.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-site request, got %d", recCross.Code)
	}

	// Disallowed Origin must be blocked.
	reqEvil := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	reqEvil.Header.Set("Origin", "https://evil.example")
	recEvil := httptest.NewRecorder()
	h.ServeHTTP(recEvil, reqEvil)
	if recEvil.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed origin, got %d", recEvil.Code)
	}

	// Allowed Origin succeeds.
	reqAllowed := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	reqAllowed.Header.Set("Origin", "http://localhost:5173")
	recAllowed := httptest.NewRecorder()
	h.ServeHTTP(recAllowed, reqAllowed)
	if recAllowed.Code != http.StatusOK {
		t.Fatalf("expected 200 for allowed origin, got %d", recAllowed.Code)
	}
}

func TestRateLimiter(t *testing.T) {
	_, res := newTestResponder(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rl := middleware.NewRateLimiter(ctx, 1, 2)
	h := rl.Middleware(res)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := range 2 {
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.RemoteAddr = "127.0.0.1:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d expected 200, got %d", i+1, rec.Code)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on burst exhaustion, got %d", rec.Code)
	}
}
