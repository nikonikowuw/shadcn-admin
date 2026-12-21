package middleware_test

import (
	"bytes"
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

	// Scheme mismatch on same host must be blocked.
	resolver, err := middleware.NewIPResolver([]string{"10.0.0.1"})
	if err != nil {
		t.Fatalf("NewIPResolver: %v", err)
	}
	hTrust := middleware.OriginCSRFWithTrust(nil, res, resolver)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	reqDowngrade := httptest.NewRequest(http.MethodPost, "https://app.example/api/v1/auth/refresh", nil)
	reqDowngrade.Host = "app.example"
	reqDowngrade.RemoteAddr = "10.0.0.1:443"
	reqDowngrade.Header.Set("X-Forwarded-Proto", "https")
	reqDowngrade.Header.Set("Origin", "http://app.example")
	recDowngrade := httptest.NewRecorder()
	hTrust.ServeHTTP(recDowngrade, reqDowngrade)
	if recDowngrade.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for scheme mismatch, got %d", recDowngrade.Code)
	}

	// Matching trusted proxy scheme and host succeeds.
	reqHTTPS := httptest.NewRequest(http.MethodPost, "https://app.example/api/v1/auth/refresh", nil)
	reqHTTPS.Host = "app.example"
	reqHTTPS.RemoteAddr = "10.0.0.1:443"
	reqHTTPS.Header.Set("X-Forwarded-Proto", "https")
	reqHTTPS.Header.Set("Origin", "https://app.example")
	recHTTPS := httptest.NewRecorder()
	hTrust.ServeHTTP(recHTTPS, reqHTTPS)
	if recHTTPS.Code != http.StatusOK {
		t.Fatalf("expected 200 for matching https origin, got %d", recHTTPS.Code)
	}
}

func TestRateLimiter(t *testing.T) {
	_, res := newTestResponder(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rl := middleware.NewRateLimiter(ctx, 1, 2, nil)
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

func TestIPResolverClientIP(t *testing.T) {
	resolver, err := middleware.NewIPResolver([]string{"10.0.0.0/8", "192.0.2.10", "2001:db8::/32"})
	if err != nil {
		t.Fatalf("NewIPResolver failed: %v", err)
	}

	cases := []struct {
		name   string
		remote string
		xff    string
		realIP string
		want   string
	}{
		{
			name:   "direct peer without forwarding headers",
			remote: "203.0.113.5:4321",
			want:   "203.0.113.5",
		},
		{
			name:   "untrusted peer XFF is ignored",
			remote: "203.0.113.5:4321",
			xff:    "198.51.100.1",
			want:   "203.0.113.5",
		},
		{
			name:   "trusted peer uses XFF",
			remote: "10.1.2.3:443",
			xff:    "198.51.100.9",
			want:   "198.51.100.9",
		},
		{
			name:   "trusted peer skips trusted hops",
			remote: "10.1.2.3:443",
			xff:    "198.51.100.1, 192.0.2.10, 10.9.8.7",
			want:   "198.51.100.1",
		},
		{
			name:   "rightmost untrusted hop wins over spoofed leftmost",
			remote: "10.1.2.3:443",
			xff:    "1.1.1.1, 198.51.100.7",
			want:   "198.51.100.7",
		},
		{
			name:   "all trusted hops fall back to remote peer",
			remote: "10.1.2.3:443",
			xff:    "192.0.2.10",
			want:   "10.1.2.3",
		},
		{
			name:   "all trusted hops with X-Real-IP still fails closed to remote peer",
			remote: "10.1.2.3:443",
			xff:    "192.0.2.10",
			realIP: "198.51.100.8",
			want:   "10.1.2.3",
		},
		{
			name:   "malformed rightmost XFF fails closed to remote peer",
			remote: "10.1.2.3:443",
			xff:    "198.51.100.7, not-an-ip",
			want:   "10.1.2.3",
		},
		{
			name:   "malformed rightmost XFF with X-Real-IP fails closed to remote peer",
			remote: "10.1.2.3:443",
			xff:    "198.51.100.7, not-an-ip",
			realIP: "198.51.100.8",
			want:   "10.1.2.3",
		},
		{
			name:   "malformed leftmost XFF is ignored when rightmost hop is untrusted",
			remote: "10.1.2.3:443",
			xff:    "not-an-ip, 198.51.100.7",
			want:   "198.51.100.7",
		},
		{
			name:   "X-Real-IP fallback for trusted peer",
			remote: "10.1.2.3:443",
			realIP: "198.51.100.8",
			want:   "198.51.100.8",
		},
		{
			name:   "XFF takes precedence over X-Real-IP",
			remote: "10.1.2.3:443",
			xff:    "198.51.100.9",
			realIP: "198.51.100.8",
			want:   "198.51.100.9",
		},
		{
			name:   "IPv6 trusted peer and client",
			remote: "[2001:db8::1]:443",
			xff:    "2001:db9::5",
			want:   "2001:db9::5",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remote
			if tc.xff != "" {
				req.Header.Set("X-Forwarded-For", tc.xff)
			}
			if tc.realIP != "" {
				req.Header.Set("X-Real-IP", tc.realIP)
			}
			if got := resolver.ClientIP(req); got != tc.want {
				t.Fatalf("ClientIP() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIPResolverNilAndInvalidConfig(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "203.0.113.9:8080"
	req.Header.Set("X-Forwarded-For", "198.51.100.1")
	req.Header.Set("X-Real-IP", "198.51.100.2")

	var nilResolver *middleware.IPResolver
	if got := nilResolver.ClientIP(req); got != "203.0.113.9" {
		t.Fatalf("nil resolver must fall back to RemoteAddr, got %q", got)
	}

	for _, bad := range []string{"", "not-an-ip", "10.0.0.0/33", "fe80::1%eth0"} {
		if _, err := middleware.NewIPResolver([]string{bad}); err == nil {
			t.Errorf("expected invalid trusted proxy %q to be rejected", bad)
		}
	}
}

func TestRateLimiterUsesResolvedClientIP(t *testing.T) {
	_, res := newTestResponder(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	resolver, err := middleware.NewIPResolver([]string{"10.0.0.1"})
	if err != nil {
		t.Fatalf("NewIPResolver failed: %v", err)
	}
	rl := middleware.NewRateLimiter(ctx, 0.001, 1, resolver)
	h := rl.Middleware(res)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	serve := func(remote, xff string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
		req.RemoteAddr = remote
		if xff != "" {
			req.Header.Set("X-Forwarded-For", xff)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	if rec := serve("10.0.0.1:1000", "198.51.100.1"); rec.Code != http.StatusOK {
		t.Fatalf("expected first request from client 1 to pass, got %d", rec.Code)
	}
	if rec := serve("10.0.0.1:1001", "198.51.100.1"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected second request from same forwarded client to be limited, got %d", rec.Code)
	}
	if rec := serve("10.0.0.1:1002", "198.51.100.2"); rec.Code != http.StatusOK {
		t.Fatalf("expected distinct forwarded client to have its own bucket, got %d", rec.Code)
	}

	// Spoofed XFF from an untrusted peer must not escape the peer's own bucket.
	if rec := serve("203.0.113.9:2000", "198.51.100.3"); rec.Code != http.StatusOK {
		t.Fatalf("expected first untrusted peer request to pass, got %d", rec.Code)
	}
	if rec := serve("203.0.113.9:2001", "198.51.100.4"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected untrusted peer XFF spoof to share the peer bucket, got %d", rec.Code)
	}
}

func TestAccessLogWithIPUnwrapAndProbeLevel(t *testing.T) {
	var buf bytes.Buffer
	log := logger.New(logger.Options{Level: "info", Format: "json", Output: &buf})
	resolver, err := middleware.NewIPResolver([]string{"10.0.0.1"})
	if err != nil {
		t.Fatalf("NewIPResolver failed: %v", err)
	}

	h := middleware.RequestID(middleware.AccessLogWithIP(log, resolver)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.WriteHeader(http.StatusOK)
			return
		}
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Fatalf("ResponseController.Flush failed through AccessLog wrapper: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		w.WriteHeader(http.StatusTeapot) // duplicate WriteHeader must not overwrite initial status
		_, _ = w.Write([]byte("ok"))
	})))

	// Healthy /healthz is suppressed at info level.
	healthReq := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	healthReq.RemoteAddr = "10.0.0.1:8080"
	h.ServeHTTP(httptest.NewRecorder(), healthReq)
	if buf.Len() != 0 {
		t.Fatalf("expected healthy /healthz to be omitted at info level, got %s", buf.String())
	}

	// API request logs resolved client IP, request_id, and first status code.
	apiReq := httptest.NewRequest(http.MethodPost, "/api/v1/items", nil)
	apiReq.RemoteAddr = "10.0.0.1:8080"
	apiReq.Header.Set("X-Forwarded-For", "198.51.100.42")
	h.ServeHTTP(httptest.NewRecorder(), apiReq)

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("decode access log JSON: %v", err)
	}
	if entry["remote_ip"] != "198.51.100.42" {
		t.Fatalf("expected resolved remote_ip 198.51.100.42, got %v", entry["remote_ip"])
	}
	if status, ok := entry["status"].(float64); !ok || int(status) != http.StatusCreated {
		t.Fatalf("expected status 201, got %v", entry["status"])
	}
	if entry["request_id"] == "" {
		t.Fatalf("expected request_id in access log")
	}
}

func TestRateLimiterKeyPrefixIsolation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, res := newTestResponder(t)
	rl := middleware.NewRateLimiter(ctx, 0.001, 1, nil).WithKeyPrefix("auth:")

	h := rl.Middleware(res)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req1.RemoteAddr = "203.0.113.10:1234"
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first request expected 200, got %d", rec1.Code)
	}

	// Second request from same IP hits auth: bucket and returns 429.
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req2.RemoteAddr = "203.0.113.10:5678"
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusTooManyRequests {
		t.Fatalf("second request expected 429, got %d", rec2.Code)
	}

	// Unprefixed limiter on same IP must not share the auth: bucket.
	rlOther := middleware.NewRateLimiter(ctx, 0.001, 1, nil)
	hOther := rlOther.Middleware(res)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	req3.RemoteAddr = "203.0.113.10:9999"
	rec3 := httptest.NewRecorder()
	hOther.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("unprefixed request expected 200, got %d", rec3.Code)
	}
}
