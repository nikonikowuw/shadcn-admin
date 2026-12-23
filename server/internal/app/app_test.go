package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"tianshu/server/internal/app"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/logger"
	"tianshu/server/internal/platform/middleware"
)

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(_ context.Context) error {
	return s.err
}

type testModuleFunc func(r chi.Router)

func (f testModuleFunc) RegisterRoutes(r chi.Router) {
	f(r)
}

func newDiscardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestApp(t *testing.T, pinger app.ReadinessPinger) *app.App {
	t.Helper()
	cat, err := i18n.NewDefaultCatalog()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	return app.NewWithDependencies(&app.Dependencies{
		Config:  config.Default(),
		Logger:  newDiscardLogger(),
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

func TestRateLimiterScopedToAPIRoutes(t *testing.T) {
	cat, err := i18n.NewDefaultCatalog()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rl := middleware.NewRateLimiter(ctx, 0.001, 1, nil)
	demo := testModuleFunc(func(r chi.Router) {
		r.Get("/ping", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	})
	a := app.NewWithDependencies(&app.Dependencies{
		Config:      config.Default(),
		Logger:      newDiscardLogger(),
		Pinger:      stubPinger{},
		Catalog:     cat,
		Modules:     []app.RouteRegistrar{demo},
		RateLimiter: rl,
		WebHandler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("<html>spa</html>"))
		}),
	})
	h := a.Handler()

	// Exhaust the API bucket: first request passes, second returns 429 JSON RATE_LIMITED.
	first := httptest.NewRecorder()
	h.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil))
	if first.Code != http.StatusOK {
		t.Fatalf("expected first /api/v1/ping 200, got %d: %s", first.Code, first.Body.String())
	}

	limitedReq := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
	limitedReq.Header.Set("Accept-Language", "zh-CN")
	limited := httptest.NewRecorder()
	h.ServeHTTP(limited, limitedReq)
	if limited.Code != http.StatusTooManyRequests {
		t.Fatalf("expected second /api/v1/ping 429, got %d: %s", limited.Code, limited.Body.String())
	}
	if limited.Header().Get(middleware.HeaderRequestID) == "" {
		t.Fatal("expected X-Request-ID header on 429 response")
	}
	var limitBody apperr.AppError
	if err := json.Unmarshal(limited.Body.Bytes(), &limitBody); err != nil {
		t.Fatalf("decode 429 body: %v", err)
	}
	if limitBody.Code != apperr.CodeRateLimited || limitBody.Message != "请求过于频繁，请稍后再试" {
		t.Fatalf("unexpected 429 body: %+v", limitBody)
	}

	// Probes and SPA assets bypass rate limiting even while the API bucket is empty.
	for _, path := range []string{"/healthz", "/readyz", "/", "/index.html"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected %s to bypass API rate limit, got %d: %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestRateLimiterAppliesToMCPRoutes(t *testing.T) {
	cat, err := i18n.NewDefaultCatalog()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rl := middleware.NewRateLimiter(ctx, 0.001, 1, nil)
	a := app.NewWithDependencies(&app.Dependencies{
		Config:      config.Default(),
		Logger:      newDiscardLogger(),
		Pinger:      stubPinger{},
		Catalog:     cat,
		RateLimiter: rl,
		MCPHandler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	})
	h := a.Handler()

	first := httptest.NewRecorder()
	h.ServeHTTP(first, httptest.NewRequest(http.MethodPost, "/mcp", nil))
	if first.Code != http.StatusOK {
		t.Fatalf("expected first /mcp 200, got %d: %s", first.Code, first.Body.String())
	}

	second := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Accept-Language", "en-US")
	h.ServeHTTP(second, req)
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("expected second /mcp 429, got %d: %s", second.Code, second.Body.String())
	}
	if second.Header().Get(middleware.HeaderRequestID) == "" {
		t.Fatal("expected X-Request-ID header on 429 /mcp response")
	}
	var limitBody apperr.AppError
	if err := json.Unmarshal(second.Body.Bytes(), &limitBody); err != nil {
		t.Fatalf("decode /mcp 429 body: %v", err)
	}
	if limitBody.Code != apperr.CodeRateLimited {
		t.Fatalf("unexpected /mcp 429 body: %+v", limitBody)
	}
}

func TestMethodNotAllowedJSONContract(t *testing.T) {
	cat, err := i18n.NewDefaultCatalog()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	demo := testModuleFunc(func(r chi.Router) {
		r.Get("/ping", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	})
	a := app.NewWithDependencies(&app.Dependencies{
		Config:  config.Default(),
		Logger:  newDiscardLogger(),
		Catalog: cat,
		Modules: []app.RouteRegistrar{demo},
	})
	h := a.Handler()

	for _, target := range []string{"/healthz", "/api/v1/ping"} {
		req := httptest.NewRequest(http.MethodPost, target, nil)
		req.Header.Set("Accept-Language", "en-US")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("expected 405 for POST %s, got %d: %s", target, rec.Code, rec.Body.String())
		}
		if rec.Header().Get(middleware.HeaderRequestID) == "" {
			t.Fatalf("expected X-Request-ID header on 405 for %s", target)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Fatalf("expected JSON content type on 405, got %q", ct)
		}
		var body apperr.AppError
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode 405 body for %s: %v", target, err)
		}
		if body.Code != apperr.CodeMethodNotAllowed || body.Message != "HTTP method not allowed" {
			t.Fatalf("unexpected 405 body for %s: %+v", target, body)
		}
	}
}

func TestPanicRecoveredAndAccessLogged(t *testing.T) {
	cat, err := i18n.NewDefaultCatalog()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	var logBuf bytes.Buffer
	log := logger.New(logger.Options{Level: "info", Format: "json", Output: &logBuf})
	panicModule := testModuleFunc(func(r chi.Router) {
		r.Post("/panic", func(http.ResponseWriter, *http.Request) {
			panic("boom")
		})
	})
	var auditReturned bool
	a := app.NewWithDependencies(&app.Dependencies{
		Config:  config.Default(),
		Logger:  log,
		Catalog: cat,
		Modules: []app.RouteRegistrar{panicModule},
		AuditMW: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				next.ServeHTTP(w, r)
				auditReturned = true
			})
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/panic", nil)
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	if !auditReturned {
		t.Fatal("panic must return through the audit middleware")
	}

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected recovered panic 500, got %d", rec.Code)
	}
	reqID := rec.Header().Get(middleware.HeaderRequestID)
	if reqID == "" {
		t.Fatal("expected X-Request-ID on panic response")
	}
	var body apperr.AppError
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode panic response: %v", err)
	}
	if body.Code != apperr.CodeInternal {
		t.Fatalf("expected %s, got %+v", apperr.CodeInternal, body)
	}

	var accessLogged, panicLogged bool
	for _, line := range strings.Split(strings.TrimSpace(logBuf.String()), "\n") {
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("decode log line %q: %v", line, err)
		}
		switch entry["msg"] {
		case "panic recovered":
			if entry["request_id"] == reqID {
				panicLogged = true
			}
		case "http request":
			if entry["path"] == "/api/v1/panic" {
				accessLogged = true
				status, ok := entry["status"].(float64)
				if !ok || int(status) != http.StatusInternalServerError {
					t.Fatalf("expected access log status 500, got %v", entry["status"])
				}
			}
		}
	}
	if !panicLogged {
		t.Fatalf("expected panic log with request_id %s, logs: %s", reqID, logBuf.String())
	}
	if !accessLogged {
		t.Fatalf("expected access log for panicked request, logs: %s", logBuf.String())
	}
}

func TestNewRejectsInvalidTrustedProxies(t *testing.T) {
	cfg := config.Default()
	cfg.Database.DSN = "postgres://u:p@127.0.0.1:1/none?sslmode=disable"
	cfg.Auth.JWTSecret = "test-secret-value-must-be-at-least-32-chars"
	cfg.Server.TrustedProxies = []string{"not-an-ip"}

	_, err := app.New(context.Background(), &cfg, newDiscardLogger())
	if err == nil || !strings.Contains(err.Error(), "client ip resolver") {
		t.Fatalf("expected client ip resolver error, got %v", err)
	}
}

func TestMetricsEndpointExposesHTTPMetrics(t *testing.T) {
	cat, err := i18n.NewDefaultCatalog()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	cfg := config.Default()
	a := app.NewWithDependencies(&app.Dependencies{
		Config:  cfg,
		Logger:  newDiscardLogger(),
		Pinger:  stubPinger{},
		Catalog: cat,
	})

	healthRec := httptest.NewRecorder()
	a.Handler().ServeHTTP(healthRec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if healthRec.Code != http.StatusOK {
		t.Fatalf("expected /healthz 200, got %d", healthRec.Code)
	}

	scrapeRec := httptest.NewRecorder()
	a.Handler().ServeHTTP(scrapeRec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if scrapeRec.Code != http.StatusOK {
		t.Fatalf("expected /metrics 200, got %d: %s", scrapeRec.Code, scrapeRec.Body.String())
	}
	body := scrapeRec.Body.String()
	if !strings.Contains(body, `tianshu_http_requests_total{method="GET",route="/healthz",status="200"} 1`) {
		t.Fatalf("expected request counter for /healthz in metrics output, got:\n%s", body)
	}
	if strings.Contains(body, `route="/metrics"`) {
		t.Fatalf("scrape requests must not be instrumented, got:\n%s", body)
	}
}

func TestMetricsEndpointDisabledWhenConfigured(t *testing.T) {
	cat, err := i18n.NewDefaultCatalog()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	cfg := config.Default()
	cfg.Server.MetricsEnabled = false
	a := app.NewWithDependencies(&app.Dependencies{
		Config:  cfg,
		Logger:  newDiscardLogger(),
		Pinger:  stubPinger{},
		Catalog: cat,
	})
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected /metrics 404 when disabled, got %d", rec.Code)
	}
}

func TestRunKeepsWorkersAliveUntilHTTPShutdownCompletes(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if closeErr := ln.Close(); closeErr != nil {
		t.Fatalf("release reserved port: %v", closeErr)
	}

	cat, err := i18n.NewDefaultCatalog()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	workerExited := make(chan struct{})

	slowModule := testModuleFunc(func(r chi.Router) {
		r.Get("/slow", func(w http.ResponseWriter, _ *http.Request) {
			close(entered)
			<-release
			w.WriteHeader(http.StatusOK)
		})
	})

	cfg := config.Default()
	cfg.Server.Host = "127.0.0.1"
	cfg.Server.Port = port
	cfg.Server.ShutdownTimeout = 5 * time.Second

	a := app.NewWithDependencies(&app.Dependencies{
		Config:  cfg,
		Logger:  newDiscardLogger(),
		Pinger:  stubPinger{},
		Catalog: cat,
		Modules: []app.RouteRegistrar{slowModule},
		Workers: []app.Worker{
			func(ctx context.Context) {
				<-ctx.Done()
				close(workerExited)
			},
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runDone := make(chan error, 1)
	go func() {
		runDone <- a.Run(ctx)
	}()

	reqErrCh := make(chan error, 1)
	go func() {
		client := &http.Client{Timeout: 5 * time.Second}
		target := "http://" + cfg.Server.Address() + "/api/v1/slow"
		deadline := time.Now().Add(2 * time.Second)
		for {
			resp, reqErr := client.Get(target)
			if reqErr == nil {
				_ = resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					reqErrCh <- errors.New("unexpected status: " + resp.Status)
					return
				}
				reqErrCh <- nil
				return
			}
			if time.Now().After(deadline) {
				reqErrCh <- reqErr
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	select {
	case <-entered:
	case runErr := <-runDone:
		t.Fatalf("app.Run exited before handler started: %v", runErr)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for slow handler to start")
	}

	cancel()

	// Workers must stay alive while server.Shutdown is still draining the in-flight request.
	select {
	case <-workerExited:
		close(release)
		t.Fatal("worker exited before in-flight HTTP request completed during shutdown")
	case <-time.After(100 * time.Millisecond):
	}

	close(release)

	if reqErr := <-reqErrCh; reqErr != nil {
		t.Fatalf("in-flight request failed during shutdown: %v", reqErr)
	}
	if runErr := <-runDone; runErr != nil {
		t.Fatalf("app.Run returned error on clean shutdown: %v", runErr)
	}
	select {
	case <-workerExited:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not exit after HTTP shutdown completed")
	}
}
