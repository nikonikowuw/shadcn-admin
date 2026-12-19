package middleware

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"tianshu/server/internal/platform/metrics"
)

// Metrics records inflight requests, request counts by method/status/route, and
// latency histograms. It must wrap Recover so panic-to-500 responses keep their
// real status code instead of the default 200.
func Metrics(m *metrics.Metrics) func(http.Handler) http.Handler {
	if m == nil {
		return func(next http.Handler) http.Handler { return next }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Scrapes are infra traffic and should not dilute API request metrics.
			if r.URL.Path == "/metrics" {
				next.ServeHTTP(w, r)
				return
			}

			m.HTTPInflightRequests.Inc()
			defer m.HTTPInflightRequests.Dec()

			start := time.Now()
			rec := &metricsResponseWriter{ResponseWriter: w, status: http.StatusOK}
			defer func(ctx context.Context) {
				// RoutePattern is resolved during routing, so read it after next returns.
				route := "unmatched"
				if rctx := chi.RouteContext(ctx); rctx != nil {
					if pattern := rctx.RoutePattern(); pattern != "" {
						route = pattern
					}
				}
				m.HTTPRequestsTotal.WithLabelValues(r.Method, strconv.Itoa(rec.status), route).Inc()
				m.HTTPRequestDuration.WithLabelValues(r.Method, route).Observe(time.Since(start).Seconds())
			}(r.Context())
			next.ServeHTTP(rec, r)
		})
	}
}

type metricsResponseWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *metricsResponseWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.status = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *metricsResponseWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.wroteHeader = true
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the underlying writer (SSE write deadlines).
func (w *metricsResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
