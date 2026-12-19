package metrics

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func scrapeBody(t *testing.T, handler http.Handler) string {
	t.Helper()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected /metrics 200, got %d", rec.Code)
	}
	body, err := io.ReadAll(rec.Body)
	if err != nil {
		t.Fatalf("read metrics body: %v", err)
	}
	return string(body)
}

func TestHandlerExposesRegisteredCollectors(t *testing.T) {
	m := New()
	m.HTTPInflightRequests.Set(2)
	m.HTTPRequestsTotal.WithLabelValues("GET", "200", "/healthz").Inc()
	m.RateLimitedTotal.Inc()
	m.AuditSyncFallbacks.Inc()
	m.AuditWriteFailures.Add(3)
	m.RegisterSSESubscriberGauge("tasks", func() int { return 4 })
	m.RegisterSSESubscriberGauge("notifications", nil)

	body := scrapeBody(t, m.Handler(""))
	for _, want := range []string{
		`tianshu_http_inflight_requests 2`,
		`tianshu_http_requests_total{method="GET",route="/healthz",status="200"} 1`,
		`tianshu_rate_limited_total 1`,
		`tianshu_audit_log_sync_fallbacks_total 1`,
		`tianshu_audit_log_write_failures_total 3`,
		`tianshu_sse_subscribers{component="tasks"} 4`,
		`tianshu_sse_subscribers{component="notifications"} 0`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("expected metrics output to contain %q\ngot:\n%s", want, body)
		}
	}
}

func TestHandlerRequiresBearerTokenWhenConfigured(t *testing.T) {
	m := New()
	handler := m.Handler("scrape-secret")

	unauthorized := httptest.NewRecorder()
	handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", unauthorized.Code)
	}

	wrong := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	wrong.Header.Set("Authorization", "Bearer wrong-token")
	wrongRec := httptest.NewRecorder()
	handler.ServeHTTP(wrongRec, wrong)
	if wrongRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 with wrong token, got %d", wrongRec.Code)
	}

	authorized := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	authorized.Header.Set("Authorization", "Bearer scrape-secret")
	okRec := httptest.NewRecorder()
	handler.ServeHTTP(okRec, authorized)
	if okRec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid token, got %d", okRec.Code)
	}
}
