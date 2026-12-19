// Package app explicitly wires platform infrastructure, vertical business modules,
// background worker lifecycles, and graceful server shutdown without magic DI.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"tianshu/server/internal/modules/apikey"
	"tianshu/server/internal/modules/asynctask"
	"tianshu/server/internal/modules/auditlog"
	"tianshu/server/internal/modules/auth"
	"tianshu/server/internal/modules/dashboard"
	"tianshu/server/internal/modules/mcp"
	"tianshu/server/internal/modules/notification"
	"tianshu/server/internal/modules/permission"
	"tianshu/server/internal/modules/role"
	"tianshu/server/internal/modules/storage"
	"tianshu/server/internal/modules/sysconfig"
	"tianshu/server/internal/modules/user"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/database"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/middleware"
	"tianshu/server/internal/platform/security"
	platformstorage "tianshu/server/internal/platform/storage"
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

// New connects PostgreSQL, optionally runs embedded migrations, wires business modules,
// and returns a ready-to-run App.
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

	res := httpx.NewResponder(log, catalog)
	authMW := auth.Authenticate(jwtMgr, res)
	originCSRF := middleware.OriginCSRF(cfg.Server.CSRFAllowedOrigins, res)

	// Explicitly wire vertical business modules (each owns its routes.go).
	authRepo := auth.NewRepo(pool)
	authSvc := auth.NewService(authRepo, jwtMgr, cfg.Auth, log)
	authHandler := auth.NewHandler(authSvc, res, cfg.Auth, authMW, originCSRF)
	permMW := func(code string) func(http.Handler) http.Handler {
		return auth.RequirePermission(authSvc, res, code)
	}
	permAnyMW := func(codes ...string) func(http.Handler) http.Handler {
		return auth.RequireAnyPermission(authSvc, res, codes...)
	}

	if seedErr := seedRBAC(ctx, pool, log); seedErr != nil {
		pool.Close()
		return nil, fmt.Errorf("seed rbac: %w", seedErr)
	}

	permissionRepo := permission.NewRepo(pool)
	permissionSvc := permission.NewService(permissionRepo)
	permissionHandler := permission.NewHandler(permissionSvc, res, authMW, permMW, permAnyMW)

	roleRepo := role.NewRepo(pool)
	roleSvc := role.NewService(roleRepo)
	roleHandler := role.NewHandler(roleSvc, res, authMW, permMW)

	userRepo := user.NewRepo(pool)
	userSvc := user.NewService(userRepo)
	userHandler := user.NewHandler(userSvc, res, authMW, permMW)

	auditlogRepo := auditlog.NewRepo(pool)
	auditlogSvc := auditlog.NewService(auditlogRepo)
	auditlogRecorder := auditlog.NewRecorder(auditlogRepo, log, 1024)
	auditlogHandler := auditlog.NewHandler(auditlogSvc, res, authMW, permMW)

	artifactStore, err := asynctask.NewLocalDiskStore(cfg.Task.ArtifactDir)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init task artifact store: %w", err)
	}
	fileBackend, err := initStorageBackend(&cfg.Storage)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init file storage backend: %w", err)
	}
	storageRepo := storage.NewRepo(pool)
	storageSvc := storage.NewService(storageRepo, fileBackend, authSvc, &cfg.Storage, log)
	storageHandler := storage.NewHandler(storageSvc, res, authMW, log)
	authSvc.WithAvatarManager(avatarStorageAdapter{svc: storageSvc})
	notificationBroker := notification.NewBroker(cfg.Database.DSN, log)
	notificationRepo := notification.NewRepo(pool)
	notificationSvc := notification.NewService(notificationRepo, notificationBroker, log)
	notificationHandler := notification.NewHandler(notificationSvc, notificationBroker, res, authMW, permMW, cfg.Task.SSEHeartbeat, log)

	taskBroker := asynctask.NewBroker(cfg.Database.DSN, log)
	taskRepo := asynctask.NewRepo(pool)
	taskSvc := asynctask.NewService(taskRepo, artifactStore, taskBroker, catalog, cfg.Task.ArtifactTTL, log)
	taskSvc.WithTerminalNotifier(notificationSvc)
	authSvc.WithRefreshReuseNotifier(notificationSvc)
	taskWorkers := river.NewWorkers()
	auditlog.RegisterExportWorker(taskSvc, taskWorkers, auditlogRepo, log)
	taskRuntime, err := asynctask.NewRuntime(pool, cfg.Task, taskWorkers, taskSvc, log)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init river runtime: %w", err)
	}
	auditlogHandler.WithTaskSubmitter(taskSvc)
	taskHandler := asynctask.NewHandler(taskSvc, taskBroker, authSvc, res, authMW, cfg.Task.SSEHeartbeat, log)

	apikeyRepo := apikey.NewRepository(pool)
	apikeySvc := apikey.NewService(apikeyRepo)
	apikeyHandler := apikey.NewHandler(apikeySvc, authSvc, res, authMW)

	dashboardRepo := dashboard.NewRepo(pool)
	dashboardSvc := dashboard.NewService(dashboardRepo)
	dashboardHandler := dashboard.NewHandler(dashboardSvc, authSvc, res, authMW, permAnyMW)

	sysconfigRepo := sysconfig.NewRepo(pool)
	sysconfigSvc := sysconfig.NewService(sysconfigRepo)
	sysconfigHandler := sysconfig.NewHandler(sysconfigSvc, res, authMW, permMW)

	policyAdapter := sysconfigPolicy{svc: sysconfigSvc, log: log}
	authSvc.WithPolicyReader(policyAdapter)
	userSvc.WithPasswordMinLength(policyAdapter.PasswordMinLength)

	userSvc.WithDisableHooks(apikeySvc.RevokeAllByUser, authSvc.RevokeUserSessions)
	userSvc.WithPasswordResetHooks(authSvc.RevokeUserSessions)
	userSvc.WithSessionRevokeHooks(authSvc.RevokeUserSessions)

	mcpHandler := mcp.NewHTTPHandler(mcp.Deps{
		Users:     userSvc,
		Roles:     roleSvc,
		AuditLogs: auditlogSvc,
		Perms:     authSvc,
		Log:       log,
	})
	mcpAuthMW := mcp.AuthenticateMCP(jwtMgr, apikeySvc, res)

	rateLimiter := middleware.NewRateLimiter(ctx, cfg.Server.RateLimitRPS, cfg.Server.RateLimitBurst, ipResolver)

	return NewWithDependencies(&Dependencies{
		Config:     *cfg,
		Logger:     log,
		DB:         pool,
		Pinger:     pool,
		Catalog:    catalog,
		WebHandler: web.Handler(),
		Modules: []RouteRegistrar{
			authHandler,
			permissionHandler,
			roleHandler,
			userHandler,
			auditlogHandler,
			taskHandler,
			storageHandler,
			apikeyHandler,
			dashboardHandler,
			sysconfigHandler,
			notificationHandler,
		},
		Workers: []Worker{
			authSvc.CleanupWorker(time.Hour),
			auditlogRecorder.Worker(),
			auditlog.NewCleanupWorker(auditlogRepo, log, 24*time.Hour, 90*24*time.Hour),
			taskBroker.Worker(),
			taskSvc.CleanupArtifactsWorker(time.Hour),
			storageSvc.CleanupWorker(time.Hour),
			notificationBroker.Worker(),
			notificationSvc.CleanupWorker(24*time.Hour, notification.DefaultRetentionDays*24*time.Hour),
		},
		IPResolver:  ipResolver,
		RateLimiter: rateLimiter,
		AuditMW: auditlog.Middleware(
			auditlogRecorder,
			ipResolver,
			auditlog.WithConfigRedaction(sysconfigSvc.LookupConfigKeyByID, sysconfig.IsSensitiveKey),
		),
		MCPHandler:         mcpHandler,
		MCPAuthMW:          mcpAuthMW,
		TaskRuntime:        taskRuntime,
		TaskBroker:         taskBroker,
		NotificationBroker: notificationBroker,
	}), nil
}

// loadCatalog merges platform default messages with each module's embedded bundles.
// Explicit wiring keeps locale ownership inside modules and fails fast on duplicates.
func loadCatalog() (*i18n.Catalog, error) {
	bundles, err := i18n.DefaultBundles()
	if err != nil {
		return nil, fmt.Errorf("load platform i18n bundles: %w", err)
	}

	loaders := []struct {
		name string
		load func() ([]i18n.Bundle, error)
	}{
		{name: "apikey", load: apikey.LocaleBundles},
		{name: "asynctask", load: asynctask.LocaleBundles},
		{name: "auditlog", load: auditlog.LocaleBundles},
		{name: "auth", load: auth.LocaleBundles},
		{name: "notification", load: notification.LocaleBundles},
		{name: "permission", load: permission.LocaleBundles},
		{name: "role", load: role.LocaleBundles},
		{name: "storage", load: storage.LocaleBundles},
		{name: "sysconfig", load: sysconfig.LocaleBundles},
		{name: "user", load: user.LocaleBundles},
	}
	for _, loader := range loaders {
		moduleBundles, err := loader.load()
		if err != nil {
			return nil, fmt.Errorf("load %s i18n bundles: %w", loader.name, err)
		}
		bundles = append(bundles, moduleBundles...)
	}

	return i18n.NewCatalog(bundles...)
}

func initStorageBackend(cfg *config.StorageConfig) (platformstorage.Store, error) {
	switch cfg.Driver {
	case "", "local":
		return platformstorage.NewLocalDiskStore(cfg.LocalDir)
	case "s3":
		return nil, errors.New("storage.driver=s3 requires registering an S3-compatible platformstorage.Store adapter")
	default:
		return nil, fmt.Errorf("unsupported storage driver: %s", cfg.Driver)
	}
}

type avatarStorageAdapter struct {
	svc *storage.Service
}

func (a avatarStorageAdapter) UploadAvatar(ctx context.Context, userID uuid.UUID, filename string, r io.Reader) (uuid.UUID, error) {
	ownerID := userID
	dto, err := a.svc.Upload(ctx, &storage.UploadParams{
		Category:     storage.CategoryAvatar,
		OriginalName: filename,
		Visibility:   storage.VisibilityAuthenticated,
		BizType:      "user_avatar",
		BizID:        userID.String(),
		UploadedBy:   &ownerID,
	}, r)
	if err != nil {
		return uuid.Nil, err
	}
	return dto.ID, nil
}

func (a avatarStorageAdapter) MaxAvatarBytes() int64 {
	if pol, ok := a.svc.PolicyFor(storage.CategoryAvatar); ok {
		return pol.MaxBytes
	}
	return 2 << 20
}

func (a avatarStorageAdapter) SoftDeleteAvatar(ctx context.Context, fileID uuid.UUID) {
	a.svc.SoftDeleteByIDBestEffort(ctx, fileID)
}

type sysconfigPolicy struct {
	svc *sysconfig.Service
	log *slog.Logger
}

func (p sysconfigPolicy) RegistrationEnabled(ctx context.Context) (bool, error) {
	enabled, found, err := p.svc.LookupBool(ctx, "feature.registration_enabled")
	if err != nil {
		return false, err
	}
	if !found {
		return true, nil
	}
	return enabled, nil
}

func (p sysconfigPolicy) PasswordMinLength(ctx context.Context) (int, error) {
	n, found, err := p.svc.LookupInt(ctx, "security.password_min_length")
	if err != nil {
		return 0, err
	}
	if !found {
		return security.MinPasswordLength, nil
	}
	return n, nil
}

func (p sysconfigPolicy) SessionTTLDisplay(ctx context.Context) string {
	val, found, err := p.svc.LookupString(ctx, "security.session_ttl_display")
	if err != nil {
		if p.log != nil {
			p.log.WarnContext(ctx, "failed to load security.session_ttl_display", slog.Any("error", err))
		}
		return ""
	}
	if !found {
		return ""
	}
	return val
}

// NewWithDependencies constructs an App from explicit dependencies (also used by unit/HTTP tests).
func NewWithDependencies(deps *Dependencies) *App {
	log := deps.Logger
	if log == nil {
		log = slog.Default()
	}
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
	workerCtx, cancelWorkers := context.WithCancel(ctx)
	var wg sync.WaitGroup
	for _, w := range a.workers {
		wg.Add(1)
		go func(fn Worker) {
			defer wg.Done()
			fn(workerCtx)
		}(w)
	}

	if a.taskRuntime != nil {
		if err := a.taskRuntime.Start(workerCtx); err != nil {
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
