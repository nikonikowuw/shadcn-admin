package middleware_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"tianshu/server/internal/platform/metrics"
	"tianshu/server/internal/platform/middleware"
)

func TestMetricsMiddlewareRecordsStatusRouteAndInflight(t *testing.T) {
	m := metrics.New()
	r := chi.NewRouter()
	r.Use(middleware.Metrics(m))
	r.Get("/items/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})
	r.Get("/boom", func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/items/42", nil))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", rec.Code)
	}

	scrape := httptest.NewRecorder()
	m.Handler("").ServeHTTP(scrape, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	bodyBytes, err := io.ReadAll(scrape.Body)
	if err != nil {
		t.Fatalf("read metrics: %v", err)
	}
	body := string(bodyBytes)

	for _, want := range []string{
		`tianshu_http_requests_total{method="GET",route="/items/{id}",status="201"} 1`,
		`tianshu_http_inflight_requests 0`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("expected %q in metrics output\ngot:\n%s", want, body)
		}
	}

	// The /metrics scrape itself must not be counted as API traffic.
	if strings.Contains(body, `route="/metrics"`) {
		t.Errorf("/metrics scrape should not be instrumented, got:\n%s", body)
	}
}
