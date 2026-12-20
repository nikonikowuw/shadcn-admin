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

	// Non-standard HTTP methods collapse to "OTHER" so arbitrary methods cannot explode label cardinality.
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("FOOBAR", "/unknown", nil))
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("BAZ123", "/unknown", nil))

	scrape2 := httptest.NewRecorder()
	m.Handler("").ServeHTTP(scrape2, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body2 := scrape2.Body.String()
	if !strings.Contains(body2, `tianshu_http_requests_total{method="OTHER",route="unmatched",status="405"} 2`) &&
		!strings.Contains(body2, `tianshu_http_requests_total{method="OTHER",route="unmatched",status="404"} 2`) {
		t.Errorf("expected arbitrary methods to collapse into method=\"OTHER\", got:\n%s", body2)
	}
	if strings.Contains(body2, `method="FOOBAR"`) || strings.Contains(body2, `method="BAZ123"`) {
		t.Errorf("raw non-standard method leaked into Prometheus labels:\n%s", body2)
	}
}
