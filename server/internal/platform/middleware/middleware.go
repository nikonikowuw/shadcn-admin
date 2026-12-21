// Package middleware provides standard net/http middlewares for request tracing,
// locale negotiation, access logging, panic recovery, CORS, CSRF, and rate limiting.
package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/logger"
	"tianshu/server/internal/platform/metrics"
)

// HeaderRequestID is the standard HTTP header used to propagate request IDs.
const HeaderRequestID = "X-Request-ID"

// RequestID ensures every request carries a safe request ID in context and sets X-Request-ID on every response.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := sanitizeRequestID(r.Header.Get(HeaderRequestID))
		if reqID == "" {
			if id, err := uuid.NewV7(); err == nil {
				reqID = id.String()
			} else {
				reqID = uuid.NewString()
			}
		}
		w.Header().Set(HeaderRequestID, reqID)
		ctx := logger.WithRequestID(r.Context(), reqID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func sanitizeRequestID(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 64 {
		return ""
	}
	for i := range len(s) {
		ch := s[i]
		valid := (ch >= 'a' && ch <= 'z') ||
			(ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') ||
			ch == '-' || ch == '_' || ch == '.'
		if !valid {
			return ""
		}
	}
	return s
}

// Locale parses the Accept-Language header and attaches the normalized locale to context.
func Locale(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		locale := i18n.ParseAcceptLanguage(r.Header.Get("Accept-Language"))
		ctx := i18n.WithLocale(r.Context(), locale)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	bytes       int
	wroteHeader bool
}

func (sr *statusRecorder) WriteHeader(status int) {
	if !sr.wroteHeader {
		sr.status = status
		sr.wroteHeader = true
	}
	sr.ResponseWriter.WriteHeader(status)
}

func (sr *statusRecorder) Write(p []byte) (int, error) {
	if !sr.wroteHeader {
		sr.status = http.StatusOK
		sr.wroteHeader = true
	}
	n, err := sr.ResponseWriter.Write(p)
	sr.bytes += n
	return n, err
}

// Unwrap exposes the underlying ResponseWriter so http.ResponseController works through AccessLog.
func (sr *statusRecorder) Unwrap() http.ResponseWriter {
	return sr.ResponseWriter
}

// AccessLogWithIP records structured HTTP access logs including status, bytes, latency,
// resolved client IP, and request_id.
func AccessLogWithIP(log *slog.Logger, resolver *IPResolver) func(http.Handler) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)

			clientIP := remoteIP(r.RemoteAddr)
			if resolver != nil {
				clientIP = resolver.ClientIP(r)
			}

			attrs := []slog.Attr{
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", rec.status),
				slog.Int("bytes", rec.bytes),
				slog.Duration("duration", time.Since(start)),
				slog.String("remote_ip", clientIP),
			}

			if rec.status < http.StatusBadRequest && isProbePath(r.URL.Path) {
				log.LogAttrs(r.Context(), slog.LevelDebug, "http request", attrs...)
				return
			}
			log.LogAttrs(r.Context(), slog.LevelInfo, "http request", attrs...)
		})
	}
}

func isProbePath(path string) bool {
	return path == "/healthz" || path == "/readyz" || path == "/metrics"
}

// Recover catches panics, logs stack traces, and writes a redacted localized 500 error response.
func Recover(log *slog.Logger, res *httpx.Responder) func(http.Handler) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func(ctx context.Context) {
				if recovered := recover(); recovered != nil {
					log.ErrorContext(ctx, "panic recovered",
						slog.Any("panic", recovered),
						slog.String("stack", string(debug.Stack())),
					)
					res.WriteError(w, r, apperr.Internal(nil))
				}
			}(r.Context())
			next.ServeHTTP(w, r)
		})
	}
}

// CORS configures explicit allowed origins with credentials support for SPA development and API clients.
func CORS(allowedOrigins []string) func(http.Handler) http.Handler {
	allowed := toOriginSet(allowedOrigins)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := normalizeOrigin(r.Header.Get("Origin"))
			if origin != "" {
				if _, ok := allowed[origin]; ok {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Access-Control-Allow-Credentials", "true")
					w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept-Language, X-Request-ID")
					w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
					w.Header().Set("Access-Control-Expose-Headers", HeaderRequestID)
					w.Header().Add("Vary", "Origin")
				}
			}

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// OriginCSRF protects Cookie-authenticated state-changing endpoints against cross-site requests
// using Sec-Fetch-Site and Origin allowlist verification.
func OriginCSRF(allowedOrigins []string, res *httpx.Responder) func(http.Handler) http.Handler {
	return OriginCSRFWithTrust(allowedOrigins, res, nil)
}

// OriginCSRFWithTrust protects Cookie-authenticated state-changing endpoints and honors
// X-Forwarded-Proto only when the direct peer matches a trusted proxy CIDR.
func OriginCSRFWithTrust(allowedOrigins []string, res *httpx.Responder, ipResolver *IPResolver) func(http.Handler) http.Handler {
	allowed := toOriginSet(allowedOrigins)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isSafeMethod(r.Method) {
				next.ServeHTTP(w, r)
				return
			}

			fetchSite := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")))
			if fetchSite == "cross-site" {
				res.WriteError(w, r, apperr.Forbidden(apperr.CodeForbidden, "cross-site request blocked"))
				return
			}

			originHeader := strings.TrimSpace(r.Header.Get("Origin"))
			if originHeader != "" {
				origin := normalizeOrigin(originHeader)
				if !isSameOrigin(origin, r, ipResolver) {
					if _, ok := allowed[origin]; !ok {
						res.WriteError(w, r, apperr.Forbidden(apperr.CodeForbidden, "origin not allowed"))
						return
					}
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

func isSafeMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions || method == http.MethodTrace
}

func requestScheme(r *http.Request, ipResolver *IPResolver) string {
	if ipResolver != nil && ipResolver.IsTrustedPeer(r) {
		if proto := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0])); proto == "http" || proto == "https" {
			return proto
		}
	}
	if r.TLS != nil {
		return "https"
	}
	return "http"
}

func isSameOrigin(origin string, r *http.Request, ipResolver *IPResolver) bool {
	if origin == "" || r.Host == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	return strings.EqualFold(u.Scheme, requestScheme(r, ipResolver)) && strings.EqualFold(u.Host, r.Host)
}

func toOriginSet(origins []string) map[string]struct{} {
	set := make(map[string]struct{}, len(origins))
	for _, o := range origins {
		if norm := normalizeOrigin(o); norm != "" {
			set[norm] = struct{}{}
		}
	}
	return set
}

func normalizeOrigin(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
}

// RateLimitBackend decides whether a client key may consume one request slot.
// Implementations are safe for concurrent use.
type RateLimitBackend interface {
	Allow(ctx context.Context, key string) (bool, error)
}

type visitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

const (
	maxMemoryVisitors     = 100_000
	memoryVisitorIdleTTL  = 3 * time.Minute
	memoryShrinkThreshold = 1024
)

// memoryBackend keeps per-key token buckets in process memory for single-node deployments.
type memoryBackend struct {
	rps         rate.Limit
	burst       int
	maxVisitors int
	mu          sync.Mutex
	visitors    map[string]*visitor
	peak        int
}

func newMemoryBackend(rps float64, burst int) *memoryBackend {
	return &memoryBackend{
		rps:         rate.Limit(rps),
		burst:       burst,
		maxVisitors: maxMemoryVisitors,
		visitors:    make(map[string]*visitor),
	}
}

func (b *memoryBackend) Allow(_ context.Context, key string) (bool, error) {
	now := time.Now()
	b.mu.Lock()
	defer b.mu.Unlock()

	v, exists := b.visitors[key]
	if !exists {
		if len(b.visitors) >= b.maxVisitors {
			b.evictStaleLocked(now.Add(-memoryVisitorIdleTTL))
			if len(b.visitors) >= b.maxVisitors {
				return false, nil
			}
		}
		v = &visitor{
			limiter: rate.NewLimiter(b.rps, b.burst),
		}
		b.visitors[key] = v
		if len(b.visitors) > b.peak {
			b.peak = len(b.visitors)
		}
	}
	v.lastSeen = now
	return v.limiter.Allow(), nil
}

func (b *memoryBackend) evictStaleLocked(cutoff time.Time) int {
	deleted := 0
	for key, v := range b.visitors {
		if v.lastSeen.Before(cutoff) {
			delete(b.visitors, key)
			deleted++
		}
	}
	if deleted == 0 {
		return 0
	}
	// Go maps never shrink their bucket arrays after delete; reallocate once usage drops sharply.
	if len(b.visitors) == 0 {
		b.visitors = make(map[string]*visitor)
		b.peak = 0
	} else if b.peak > memoryShrinkThreshold && len(b.visitors) < b.peak/4 {
		compacted := make(map[string]*visitor, len(b.visitors))
		for k, v := range b.visitors {
			compacted[k] = v
		}
		b.visitors = compacted
		b.peak = len(compacted)
	}
	return deleted
}

func (b *memoryBackend) cleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cutoff := time.Now().Add(-memoryVisitorIdleTTL)
			b.mu.Lock()
			b.evictStaleLocked(cutoff)
			b.mu.Unlock()
		}
	}
}

// RateLimiter enforces per-IP token bucket limits with the configured backend.
type RateLimiter struct {
	resolver  *IPResolver
	backend   RateLimitBackend
	metrics   *metrics.Metrics
	log       *slog.Logger
	keyPrefix string
}

// NewRateLimiter starts an in-memory per-IP rate limiter whose cleanup goroutine stops when ctx is cancelled.
// A nil resolver falls back to RemoteAddr so tests and direct construction stay safe.
// Single-node only: use NewPGSharedRateLimiter when running multiple API replicas.
func NewRateLimiter(ctx context.Context, rps float64, burst int, resolver *IPResolver) *RateLimiter {
	backend := newMemoryBackend(rps, burst)
	go backend.cleanupLoop(ctx)
	return &RateLimiter{
		resolver: resolver,
		backend:  backend,
		log:      slog.Default(),
	}
}

// NewPGSharedRateLimiter stores token buckets in PostgreSQL so every API replica
// enforces one global per-IP limit. Backend errors fail open (request allowed) and
// are logged, so a database hiccup degrades rate limiting instead of the whole API.
func NewPGSharedRateLimiter(ctx context.Context, pool *pgxpool.Pool, rps float64, burst int, resolver *IPResolver, log *slog.Logger) *RateLimiter {
	rl := NewPGSharedRateLimiterWithoutCleanup(pool, rps, burst, resolver, log)
	go rl.backend.(*pgTokenBucketBackend).cleanupLoop(ctx) //nolint:errcheck // type guaranteed by NewPGSharedRateLimiterWithoutCleanup
	return rl
}

// NewPGSharedRateLimiterWithoutCleanup shares the PostgreSQL token bucket table
// without starting another cleanup loop when another limiter in the process already prunes it.
func NewPGSharedRateLimiterWithoutCleanup(pool *pgxpool.Pool, rps float64, burst int, resolver *IPResolver, log *slog.Logger) *RateLimiter {
	if log == nil {
		log = slog.Default()
	}
	return &RateLimiter{
		resolver: resolver,
		backend:  newPGTokenBucketBackend(pool, rps, burst, log),
		log:      log,
	}
}

// WithMetrics attaches Prometheus counters (429 responses) to the limiter.
func (rl *RateLimiter) WithMetrics(m *metrics.Metrics) *RateLimiter {
	rl.metrics = m
	return rl
}

// WithKeyPrefix namespaces bucket keys (e.g. "auth:") so multiple limiters can
// share the same PostgreSQL rate_limit_buckets table without colliding.
func (rl *RateLimiter) WithKeyPrefix(prefix string) *RateLimiter {
	rl.keyPrefix = prefix
	return rl
}

// Middleware rejects requests exceeding the per-IP token bucket with 429 RATE_LIMITED.
func (rl *RateLimiter) Middleware(res *httpx.Responder) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := rl.keyPrefix + rl.resolver.ClientIP(r)
			allowed, err := rl.backend.Allow(r.Context(), key)
			if err != nil {
				rl.log.WarnContext(r.Context(), "rate limit backend unavailable; allowing request", slog.Any("error", err))
				allowed = true
			}
			if !allowed {
				if rl.metrics != nil {
					rl.metrics.RateLimitedTotal.Inc()
				}
				res.WriteError(w, r, apperr.RateLimited())
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
