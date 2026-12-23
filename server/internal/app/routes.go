package app

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/middleware"
)

// RouteRegistrar is implemented by each vertical business module in its own routes.go.
type RouteRegistrar interface {
	RegisterRoutes(r chi.Router)
}

func buildRouter(deps *Dependencies, log *slog.Logger, res *httpx.Responder) chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Locale)
	// Metrics wraps Recover so panic-to-500 responses keep their real status code.
	r.Use(middleware.Metrics(deps.Metrics))
	// AccessLog must wrap Recover so panic responses are still recorded with status 500.
	r.Use(middleware.AccessLogWithIP(log, deps.IPResolver))
	r.Use(middleware.Recover(log, res))
	r.Use(middleware.CORS(deps.Config.Server.CORSAllowedOrigins))

	methodNotAllowed := func(w http.ResponseWriter, r *http.Request) {
		res.WriteError(w, r, apperr.MethodNotAllowed(apperr.CodeMethodNotAllowed, "method not allowed"))
	}

	// Liveness probe: confirms the Go process is responsive without external I/O.
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpx.OK(w, map[string]string{
			"status": "ok",
			"app":    deps.Config.App.Name,
		})
	})

	// Readiness probe: verifies PostgreSQL connectivity before serving traffic.
	r.Get("/readyz", res.Wrap(func(w http.ResponseWriter, r *http.Request) error {
		if deps.Pinger == nil {
			return apperr.New(http.StatusServiceUnavailable, apperr.CodeServiceUnavailable, "database is not initialized")
		}
		pingCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := deps.Pinger.Ping(pingCtx); err != nil {
			return apperr.New(http.StatusServiceUnavailable, apperr.CodeServiceUnavailable, "database ping failed").WithCause(err)
		}
		httpx.OK(w, map[string]string{"status": "ready"})
		return nil
	}))

	// Prometheus scrape endpoint: outside /api/v1 so probes, auth, and audit stay unaffected.
	if deps.Metrics != nil && deps.Config.Server.MetricsEnabled {
		r.Get("/metrics", deps.Metrics.Handler(deps.Config.Server.MetricsToken).ServeHTTP)
	}

	// Mount every registered business module cleanly under /api/v1.
	// Rate limiting is scoped to API traffic so probes and embedded SPA assets stay reachable.
	r.Route("/api/v1", func(api chi.Router) {
		if deps.RateLimiter != nil {
			api.Use(deps.RateLimiter.Middleware(res))
		}
		if deps.AuditMW != nil {
			api.Use(deps.AuditMW)
			// Let the audit recorder observe a 500 instead of unwinding past it.
			api.Use(middleware.Recover(log, res))
		}
		api.MethodNotAllowed(methodNotAllowed)
		for _, mod := range deps.Modules {
			mod.RegisterRoutes(api)
		}
		api.NotFound(func(w http.ResponseWriter, r *http.Request) {
			res.WriteError(w, r, apperr.NotFound(apperr.CodeNotFound, "endpoint not found"))
		})
	})

	if deps.MCPHandler != nil {
		r.Route("/mcp", func(mcpRouter chi.Router) {
			if deps.RateLimiter != nil {
				mcpRouter.Use(deps.RateLimiter.Middleware(res))
			}
			if deps.MCPAuthMW != nil {
				mcpRouter.Use(deps.MCPAuthMW)
			}
			mcpRouter.Handle("/", deps.MCPHandler)
		})
	}

	r.MethodNotAllowed(methodNotAllowed)

	if deps.WebHandler != nil {
		r.NotFound(deps.WebHandler.ServeHTTP)
	} else {
		r.NotFound(func(w http.ResponseWriter, r *http.Request) {
			res.WriteError(w, r, apperr.NotFound(apperr.CodeNotFound, "route not found"))
		})
	}

	return r
}
