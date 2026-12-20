// Package app explicitly wires platform infrastructure, vertical business modules,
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

	"tianshu/server/internal/modules/asynctask"
	"tianshu/server/internal/modules/notification"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/database"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/metrics"
	"tianshu/server/internal/platform/middleware"
	"tianshu/server/internal/platform/security"
	"tianshu/server/migrations"
)

// ReadinessPinger checks backing dependency health for /readyz.
type ReadinessPinger interface {
	Ping(ctx context.Context) error
}

// Worker is a managed background task whose lifetime is bound to the application root context.
type Worker func(ctx context.Context)

// Dependencies holds explicitly wired collaborators for App construction and testing.
type Dependencies struct {
	Config             config.Config
	Logger             *slog.Logger
	DB                 *pgxpool.Pool
	Pinger             ReadinessPinger
	Catalog            *i18n.Catalog
	WebHandler         http.Handler
	Modules            []RouteRegistrar
	Workers            []Worker
	IPResolver         *middleware.IPResolver
	RateLimiter        *middleware.RateLimiter
	AuditMW            func(http.Handler) http.Handler
	MCPHandler         http.Handler
	MCPAuthMW          func(http.Handler) http.Handler
	TaskRuntime        *asynctask.Runtime
	TaskBroker         *asynctask.Broker
	NotificationBroker *notification.Broker
	Metrics            *metrics.Metrics
}

// App represents the assembled HTTP server and managed background workers.
type App struct {
	cfg                config.Config
	log                *slog.Logger
	db                 *pgxpool.Pool
	router             chi.Router
	server             *http.Server
	workers            []Worker
	taskRuntime        *asynctask.Runtime
	taskBroker         *asynctask.Broker
	notificationBroker *notification.Broker
}

// New connects PostgreSQL, optionally runs embedded migrations, delegates module
// wiring to wire(), and returns a ready-to-run App.
func New(ctx context.Context, cfg *config.Config, log *slog.Logger) (*App, error) {
	if log == nil {
		log = slog.Default()
	}

	catalog, err := loadCatalog()
	if err != nil {
		return nil, fmt.Errorf("init i18n catalog: %w", err)
	}

	jwtMgr, err := security.NewJWTManager(cfg.Auth.JWTSecret, cfg.Auth.JWTIssuer, cfg.Auth.AccessTokenTTL)
	if err != nil {
		return nil, fmt.Errorf("init jwt manager: %w", err)
	}

	ipResolver, err := middleware.NewIPResolver(cfg.Server.TrustedProxies)
	if err != nil {
		return nil, fmt.Errorf("init client ip resolver: %w", err)
	}

	pool, err := database.NewPool(ctx, cfg.Database)
	if err != nil {
		return nil, fmt.Errorf("init database pool: %w", err)
	}

	if cfg.Database.AutoMigrate {
		if migErr := database.MigrateUp(ctx, pool, migrations.FS); migErr != nil {
			pool.Close()
			return nil, fmt.Errorf("auto migrate database: %w", migErr)
		}
		log.InfoContext(ctx, "database migrations up to date")
	}

	deps, err := wire(ctx, cfg, log, pool, catalog, jwtMgr, ipResolver, metrics.New())
	if err != nil {
		pool.Close()
		return nil, err
	}
	return NewWithDependencies(deps), nil
}

// NewWithDependencies constructs an App from explicit dependencies (also used by unit/HTTP tests).
func NewWithDependencies(deps *Dependencies) *App {
	log := deps.Logger
	if log == nil {
		log = slog.Default()
	}
	if deps.Metrics == nil {
		deps.Metrics = metrics.New()
	}
	registerRuntimeMetrics(deps, log)

	res := httpx.NewResponder(log, deps.Catalog)
	r := buildRouter(deps, log, res)

	srv := &http.Server{
		Addr:              deps.Config.Server.Address(),
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       deps.Config.Server.ReadTimeout,
		WriteTimeout:      deps.Config.Server.WriteTimeout,
		IdleTimeout:       deps.Config.Server.IdleTimeout,
	}

	return &App{
		cfg:                deps.Config,
		log:                log,
		db:                 deps.DB,
		router:             r,
		server:             srv,
		workers:            deps.Workers,
		taskRuntime:        deps.TaskRuntime,
		taskBroker:         deps.TaskBroker,
		notificationBroker: deps.NotificationBroker,
	}
}

// registerRuntimeMetrics attaches scrape-time gauges and collectors that depend on live collaborators.
func registerRuntimeMetrics(deps *Dependencies, log *slog.Logger) {
	if deps.TaskBroker != nil {
		deps.Metrics.RegisterSSESubscriberGauge("tasks", deps.TaskBroker.SubscriberCount)
	}
	if deps.NotificationBroker != nil {
		deps.Metrics.RegisterSSESubscriberGauge("notifications", deps.NotificationBroker.SubscriberCount)
	}
	deps.Metrics.RegisterRiverQueueDepth(deps.DB, log)
}

// Handler exposes the assembled HTTP router for testing.
func (a *App) Handler() http.Handler {
	return a.router
}

// Close releases backing database resources owned by App.
func (a *App) Close() {
	if a.db != nil {
		a.db.Close()
	}
}

// Run starts background workers, the River task runtime, and the HTTP server,
// then shuts down gracefully in dependency order when ctx is cancelled.
func (a *App) Run(ctx context.Context) error {
	// Detach background workers from ctx so audit draining and listeners stay alive
	// until server.Shutdown and taskRuntime.Stop complete; cancelWorkers fires after both.
	workerCtx, cancelWorkers := context.WithCancel(context.WithoutCancel(ctx))
	var wg sync.WaitGroup
	for _, w := range a.workers {
		wg.Add(1)
		go func(fn Worker) {
			defer wg.Done()
			fn(workerCtx)
		}(w)
	}

	if a.taskRuntime != nil {
		// River uses SoftStopTimeout to detach active job execution from ctx, so
		// passing ctx triggers a graceful soft stop on shutdown without aborting jobs.
		if err := a.taskRuntime.Start(ctx); err != nil {
			cancelWorkers()
			wg.Wait()
			a.Close()
			return err
		}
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

	// Close active SSE streams before draining HTTP so Shutdown does not wait until timeout.
	if a.taskBroker != nil {
		a.taskBroker.Close()
	}
	if a.notificationBroker != nil {
		a.notificationBroker.Close()
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.WithoutCancel(ctx), a.cfg.Server.ShutdownTimeout)
	defer cancelShutdown()

	if err := a.server.Shutdown(shutdownCtx); err != nil && runErr == nil {
		runErr = fmt.Errorf("graceful http shutdown: %w", err)
	}

	// Give River its own shutdown budget so HTTP draining cannot starve SoftStopTimeout.
	if a.taskRuntime != nil {
		taskStopTimeout := a.cfg.Server.ShutdownTimeout
		if taskStopTimeout < 15*time.Second {
			taskStopTimeout = 15 * time.Second
		}
		taskStopCtx, cancelTaskStop := context.WithTimeout(context.WithoutCancel(ctx), taskStopTimeout)
		defer cancelTaskStop()
		if err := a.taskRuntime.Stop(taskStopCtx); err != nil && runErr == nil {
			runErr = fmt.Errorf("graceful task runtime shutdown: %w", err)
		}
	}

	cancelWorkers()
	wg.Wait()
	a.Close()

	return runErr
}
