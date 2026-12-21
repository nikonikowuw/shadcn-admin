// Package metrics owns the process-local Prometheus registry and the shared
// collectors for HTTP traffic, rate limiting, audit persistence, SSE
// subscriptions, and River queue depth reporting.
package metrics

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics groups a private registry and the collectors shared across the process.
// Every App instance owns its own registry so tests never collide on global state.
type Metrics struct {
	registry *prometheus.Registry

	HTTPRequestsTotal    *prometheus.CounterVec
	HTTPRequestDuration  *prometheus.HistogramVec
	HTTPInflightRequests prometheus.Gauge

	RateLimitedTotal prometheus.Counter

	AuditSyncFallbacks prometheus.Counter
	AuditWriteFailures prometheus.Counter
}

// New constructs a Metrics registry with all built-in collectors registered.
func New() *Metrics {
	reg := prometheus.NewRegistry()
	m := &Metrics{
		registry: reg,
		HTTPRequestsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "tianshu_http_requests_total",
			Help: "Total HTTP requests processed, partitioned by method, status code, and route pattern.",
		}, []string{"method", "status", "route"}),
		HTTPRequestDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "tianshu_http_request_duration_seconds",
			Help:    "HTTP request latency in seconds, partitioned by method and route pattern.",
			Buckets: prometheus.DefBuckets,
		}, []string{"method", "route"}),
		HTTPInflightRequests: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "tianshu_http_inflight_requests",
			Help: "Number of HTTP requests currently being served.",
		}),
		RateLimitedTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "tianshu_rate_limited_total",
			Help: "Number of requests rejected by the rate limiter with HTTP 429.",
		}),
		AuditSyncFallbacks: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "tianshu_audit_log_sync_fallbacks_total",
			Help: "Audit events sent through synchronous fallback because the async queue was saturated.",
		}),
		AuditWriteFailures: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "tianshu_audit_log_write_failures_total",
			Help: "Audit events that could not be persisted to PostgreSQL.",
		}),
	}
	reg.MustRegister(
		m.HTTPRequestsTotal,
		m.HTTPRequestDuration,
		m.HTTPInflightRequests,
		m.RateLimitedTotal,
		m.AuditSyncFallbacks,
		m.AuditWriteFailures,
	)
	return m
}

// Handler returns the Prometheus scrape handler. When token is non-empty the
// endpoint requires an Authorization: Bearer <token> header.
func (m *Metrics) Handler(token string) http.Handler {
	h := promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return h
	}
	expected := []byte(trimmed)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, provided, ok := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") ||
			subtle.ConstantTimeCompare([]byte(provided), expected) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// RegisterSSESubscriberGauge registers a scrape-time gauge of live SSE
// subscribers for component (for example "tasks" or "notifications").
func (m *Metrics) RegisterSSESubscriberGauge(component string, count func() int) {
	m.registry.MustRegister(&sseSubscriberCollector{
		desc: prometheus.NewDesc(
			"tianshu_sse_subscribers",
			"Number of active SSE subscribers by component.",
			nil,
			prometheus.Labels{"component": component},
		),
		count: count,
	})
}

type sseSubscriberCollector struct {
	desc  *prometheus.Desc
	count func() int
}

func (c *sseSubscriberCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.desc
}

func (c *sseSubscriberCollector) Collect(ch chan<- prometheus.Metric) {
	value := 0
	if c.count != nil {
		value = c.count()
	}
	ch <- prometheus.MustNewConstMetric(c.desc, prometheus.GaugeValue, float64(value))
}

// RegisterRiverQueueDepth registers a scrape-time collector reporting the
// number of non-terminal River jobs per queue and state.
func (m *Metrics) RegisterRiverQueueDepth(pool *pgxpool.Pool, log *slog.Logger) {
	if pool == nil {
		return
	}
	if log == nil {
		log = slog.Default()
	}
	m.registry.MustRegister(&riverQueueCollector{pool: pool, log: log})
}

type riverQueueCollector struct {
	pool *pgxpool.Pool
	log  *slog.Logger
}

const riverQueueDepthSQL = `
SELECT
    queue,
    state::text AS state,
    count(*) AS jobs
FROM river_job
WHERE state IN ('available', 'pending', 'retryable', 'running', 'scheduled')
GROUP BY queue, state
`

var riverQueueDesc = prometheus.NewDesc(
	"tianshu_river_jobs",
	"Number of non-terminal River jobs by queue and state.",
	[]string{"queue", "state"},
	nil,
)

func (c *riverQueueCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- riverQueueDesc
}

func (c *riverQueueCollector) Collect(ch chan<- prometheus.Metric) {
	// Scrape-time queries must stay bounded so a slow database cannot stall /metrics.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	rows, err := c.pool.Query(ctx, riverQueueDepthSQL)
	if err != nil {
		c.log.Warn("scrape river queue depth failed", slog.Any("error", err))
		return
	}
	defer rows.Close()

	for rows.Next() {
		var queue, state string
		var jobs int64
		if scanErr := rows.Scan(&queue, &state, &jobs); scanErr != nil {
			c.log.Warn("scan river queue depth row failed", slog.Any("error", scanErr))
			return
		}
		ch <- prometheus.MustNewConstMetric(riverQueueDesc, prometheus.GaugeValue, float64(jobs), queue, state)
	}
	if err := rows.Err(); err != nil {
		c.log.Warn("iterate river queue depth rows failed", slog.Any("error", err))
	}
}
