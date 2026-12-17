// Package app explicitly wires platform infrastructure, HTTP routes,
// background worker lifecycles, and graceful server shutdown without magic DI.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/database"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/middleware"
	"tianshu/server/internal/platform/security"
	"tianshu/server/migrations"
	"tianshu/web"
)

// ReadinessPinger checks backing dependency health for /readyz.
type ReadinessPinger interface {
	Ping(ctx context.Context) error
}

// Worker is a managed background task whose lifetime is bound to the application root context.
type Worker func(ctx context.Context)

// Dependencies holds explicitly wired collaborators for App construction and testing.
type Dependencies struct {
	Config      config.Config
	Logger      *slog.Logger
	DB          *pgxpool.Pool
	Pinger      ReadinessPinger
	Catalog     *i18n.Catalog
	JWT         *security.JWTManager
	WebHandler  http.Handler
	Workers     []Worker
	RateLimiter *middleware.RateLimiter
}

// App represents the assembled HTTP server and managed background workers.
type App struct {
	cfg     config.Config
	log     *slog.Logger
	db      *pgxpool.Pool
	router  chi.Router
	server  *http.Server
	workers []Worker
}

// New connects PostgreSQL, optionally runs embedded migrations, and builds an App.
func New(ctx context.Context, cfg *config.Config, log *slog.Logger) (*App, error) {
	if log == nil {
		log = slog.Default()
	}

	catalog, err := i18n.NewDefaultCatalog()
	if err != nil {
		return nil, fmt.Errorf("init i18n catalog: %w", err)
	}

	jwtMgr, err := security.NewJWTManager(cfg.Auth.JWTSecret, cfg.Auth.JWTIssuer, cfg.Auth.AccessTokenTTL)
	if err != nil {
		return nil, fmt.Errorf("init jwt manager: %w", err)
	}

	pool, err := database.NewPool(ctx, cfg.Database)
	if err != nil {
		return nil, fmt.Errorf("init database pool: %w", err)
	}

	if cfg.Database.AutoMigrate {
		if err := database.MigrateUp(ctx, pool, migrations.FS); err != nil {
			pool.Close()
			return nil, fmt.Errorf("auto migrate database: %w", err)
		}
		log.InfoContext(ctx, "database migrations up to date")
	}

	rateLimiter := middleware.NewRateLimiter(ctx, cfg.Server.RateLimitRPS, cfg.Server.RateLimitBurst)

	return NewWithDependencies(&Dependencies{
		Config:      *cfg,
		Logger:      log,
		DB:          pool,
		Pinger:      pool,
		Catalog:     catalog,
		JWT:         jwtMgr,
		WebHandler:  web.Handler(),
		RateLimiter: rateLimiter,
	}), nil
}

// NewWithDependencies constructs an App from explicit dependencies (also used by unit/HTTP tests).
func NewWithDependencies(deps *Dependencies) *App {
	log := deps.Logger
	if log == nil {
		log = slog.Default()
	}
	res := httpx.NewResponder(log, deps.Catalog)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Locale)
	r.Use(middleware.Recover(log, res))
	r.Use(middleware.AccessLog(log))
	r.Use(middleware.CORS(deps.Config.Server.CORSAllowedOrigins))
	if deps.RateLimiter != nil {
		r.Use(deps.RateLimiter.Middleware(res))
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

	// API v1 sub-router prepared for business modules in Phase 2.
	r.Route("/api/v1", func(api chi.Router) {
		api.NotFound(func(w http.ResponseWriter, r *http.Request) {
			res.WriteError(w, r, apperr.NotFound(apperr.CodeNotFound, "endpoint not found"))
		})
	})

	if deps.WebHandler != nil {
		r.NotFound(deps.WebHandler.ServeHTTP)
	} else {
		r.NotFound(func(w http.ResponseWriter, r *http.Request) {
			res.WriteError(w, r, apperr.NotFound(apperr.CodeNotFound, "route not found"))
		})
	}

	srv := &http.Server{
		Addr:              deps.Config.Server.Address(),
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       deps.Config.Server.ReadTimeout,
		WriteTimeout:      deps.Config.Server.WriteTimeout,
		IdleTimeout:       deps.Config.Server.IdleTimeout,
	}

	return &App{
		cfg:     deps.Config,
		log:     log,
		db:      deps.DB,
		router:  r,
		server:  srv,
		workers: deps.Workers,
	}
}

// Handler exposes the assembled HTTP router for testing.
func (a *App) Handler() http.Handler {
	return a.router
}

// Run starts background workers and the HTTP server, then shuts down gracefully when ctx is cancelled.
func (a *App) Run(ctx context.Context) error {
	workerCtx, cancelWorkers := context.WithCancel(ctx)
	var wg sync.WaitGroup
	for _, w := range a.workers {
		wg.Add(1)
		go func(fn Worker) {
			defer wg.Done()
			fn(workerCtx)
		}(w)
	}

	errCh := make(chan error, 1)
	go func() {
		a.log.InfoContext(ctx, "http server listening",
			slog.String("addr", a.server.Addr),
			slog.String("env", a.cfg.App.Env),
		)
		if err := a.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	var runErr error
	select {
	case <-ctx.Done():
		a.log.Info("shutdown signal received, draining connections")
	case err := <-errCh:
		runErr = err
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.WithoutCancel(ctx), a.cfg.Server.ShutdownTimeout)
	defer cancelShutdown()

	if err := a.server.Shutdown(shutdownCtx); err != nil && runErr == nil {
		runErr = fmt.Errorf("graceful http shutdown: %w", err)
	}

	cancelWorkers()
	wg.Wait()

	if a.db != nil {
		a.db.Close()
	}

	return runErr
}
