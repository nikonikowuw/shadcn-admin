package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"tianshu/server/internal/modules/asynctask"
	"tianshu/server/internal/modules/auditlog"
	"tianshu/server/internal/modules/auth"
	"tianshu/server/internal/modules/auth/oauthp"
	"tianshu/server/internal/modules/dashboard"
	"tianshu/server/internal/modules/mcp"
	"tianshu/server/internal/modules/notification"
	"tianshu/server/internal/modules/storage"
	"tianshu/server/internal/modules/sysconfig"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/metrics"
	"tianshu/server/internal/platform/middleware"
	"tianshu/server/internal/platform/security"
	"tianshu/web"
)

// wire assembles every vertical module, background worker, and cross-module hook
// into explicit Dependencies. app.go owns infrastructure and lifecycle; this file
// owns business wiring, split further by domain in wire_identity.go / adapters.go.
func wire(
	ctx context.Context,
	cfg *config.Config,
	log *slog.Logger,
	pool *pgxpool.Pool,
	catalog *i18n.Catalog,
	jwtMgr *security.JWTManager,
	ipResolver *middleware.IPResolver,
	m *metrics.Metrics,
) (*Dependencies, error) {
	res := httpx.NewResponder(log, catalog)
	var activeUserCheck func(context.Context, uuid.UUID) (bool, error)
	authMW := auth.AuthenticateWithActiveCheck(jwtMgr, res, func(ctx context.Context, userID uuid.UUID) (bool, error) {
		if activeUserCheck == nil {
			return true, nil
		}
		return activeUserCheck(ctx, userID)
	})
	originCSRF := middleware.OriginCSRFWithTrust(cfg.Server.CSRFAllowedOrigins, res, ipResolver)

	defaults := seedDefaults{
		oauthEnabled: cfg.Auth.OAuth != nil && cfg.Auth.OAuth.Enabled,
		refreshTTL:   cfg.Auth.RefreshTokenTTL,
		maxUpload:    cfg.Storage.MaxUploadBytes,
		maxAvatar:    cfg.Storage.MaxAvatarBytes,
		exportTTL:    cfg.Storage.DefaultExportTTL,
		artifactTTL:  cfg.Task.ArtifactTTL,
	}
	if seedErr := seedRBAC(ctx, pool, log, defaults); seedErr != nil {
		return nil, fmt.Errorf("seed rbac: %w", seedErr)
	}

	ident := wireIdentity(pool, cfg, log, jwtMgr, res, authMW, originCSRF)
	activeUserCheck = ident.authSvc.IsUserActive
	ident.authHandler.WithClientIPResolver(ipResolver.ClientIP)

	storageBackend, err := initStorageBackend(&cfg.Storage)
	if err != nil {
		return nil, fmt.Errorf("init file storage backend: %w", err)
	}
	artifactStore, err := initArtifactStore(cfg, storageBackend)
	if err != nil {
		return nil, fmt.Errorf("init task artifact store: %w", err)
	}

	auditlogRepo := auditlog.NewRepo(pool)
	auditlogSvc := auditlog.NewService(auditlogRepo)
	auditlogRecorder := auditlog.NewRecorder(auditlogRepo, log, 1024).WithMetrics(m)
	auditlogHandler := auditlog.NewHandler(auditlogSvc, res, authMW, ident.permMW)

	storageRepo := storage.NewRepo(pool)
	storageSvc := storage.NewService(storageRepo, storageBackend, ident.authSvc, &cfg.Storage, log)
	storageHandler := storage.NewHandler(storageSvc, res, authMW, cfg.Server.WriteTimeout, log)
	ident.authSvc.WithAvatarManager(avatarStorageAdapter{svc: storageSvc})
	ident.userSvc.WithAvatarDeleteHook(storageSvc.SoftDeleteByIDBestEffort)

	notificationBroker := notification.NewBroker(cfg.Database.DSN, log)
	notificationRepo := notification.NewRepo(pool)
	notificationSvc := notification.NewService(notificationRepo, notificationBroker, log)
	notificationHandler := notification.NewHandler(notificationSvc, notificationBroker, res, authMW, ident.permMW, cfg.Task.SSEHeartbeat, log)

	taskBroker := asynctask.NewBroker(cfg.Database.DSN, log)
	taskRepo := asynctask.NewRepo(pool)
	taskSvc := asynctask.NewService(taskRepo, artifactStore, taskBroker, catalog, cfg.Task.ArtifactTTL, log)
	taskSvc.WithTerminalNotifier(notificationSvc)
	ident.authSvc.WithRefreshReuseNotifier(notificationSvc)
	taskWorkers := river.NewWorkers()
	auditlog.RegisterExportWorker(taskSvc, taskWorkers, auditlogRepo, log)
	taskRuntime, err := asynctask.NewRuntime(pool, cfg.Task, taskWorkers, taskSvc, log)
	if err != nil {
		return nil, fmt.Errorf("init river runtime: %w", err)
	}
	auditlogHandler.WithTaskSubmitter(taskSvc)
	taskHandler := asynctask.NewHandler(taskSvc, taskBroker, ident.authSvc, res, authMW, cfg.Task.SSEHeartbeat, log)

	dashboardRepo := dashboard.NewRepo(pool)
	dashboardSvc := dashboard.NewService(dashboardRepo)
	dashboardHandler := dashboard.NewHandler(dashboardSvc, ident.authSvc, res, authMW, ident.permAnyMW)

	sysconfigRepo := sysconfig.NewRepo(pool)
	sysconfigSvc := sysconfig.NewService(sysconfigRepo).WithLogoManager(brandingLogoAdapter{svc: storageSvc})
	sysconfigHandler := sysconfig.NewHandler(sysconfigSvc, res, authMW, ident.permMW)

	policyAdapter := sysconfigPolicy{svc: sysconfigSvc, cfg: cfg, log: log}
	ident.authSvc.WithPolicyReader(policyAdapter)
	ident.userSvc.WithPasswordPolicy(policyAdapter.PasswordPolicy)
	storageSvc.WithDynamicLimits(policyAdapter.StorageLimits)
	taskSvc.WithArtifactTTLReader(policyAdapter.TaskArtifactTTL)

	oauthMgr, oauthErr := auth.NewOAuthManager(ctx, cfg.Auth.OAuth, oauthp.DefaultRegistry(), nil)
	if oauthErr != nil {
		return nil, fmt.Errorf("init oauth manager: %w", oauthErr)
	}
	explicitOAuthKey := ""
	if cfg.Auth.OAuth != nil {
		explicitOAuthKey = cfg.Auth.OAuth.EncryptionKey
	}
	oauthMgr.WithDynamicStore(
		ident.authRepo,
		policyAdapter,
		explicitOAuthKey,
		cfg.Auth.JWTSecret,
		cfg.App.Env == "production",
	)
	ident.authHandler.WithOAuthManager(oauthMgr)

	mcpHandler := mcp.NewHTTPHandler(mcp.Deps{
		Users:     ident.userSvc,
		Roles:     ident.roleSvc,
		AuditLogs: auditlogSvc,
		Perms:     ident.authSvc,
		Log:       log,
	})
	mcpAuthMW := mcp.AuthenticateMCP(jwtMgr, ident.apikeySvc, res)

	rateLimiter, err := wireRateLimiter(ctx, cfg, pool, ipResolver, m, log, cfg.Server.RateLimitRPS, cfg.Server.RateLimitBurst, "", true)
	if err != nil {
		return nil, err
	}
	// Auth endpoints share the same PostgreSQL bucket table, so only the primary limiter runs cleanup.
	authRateLimiter, err := wireRateLimiter(ctx, cfg, pool, ipResolver, m, log, cfg.Server.AuthRateLimitRPS, cfg.Server.AuthRateLimitBurst, "auth:", false)
	if err != nil {
		return nil, err
	}
	ident.authHandler.WithAuthRateLimiter(authRateLimiter.Middleware(res))

	return &Dependencies{
		Config:     *cfg,
		Logger:     log,
		DB:         pool,
		Pinger:     pool,
		Catalog:    catalog,
		WebHandler: web.Handler(),
		Modules: []RouteRegistrar{
			ident.authHandler,
			ident.permissionHandler,
			ident.roleHandler,
			ident.userHandler,
			auditlogHandler,
			taskHandler,
			storageHandler,
			ident.apikeyHandler,
			dashboardHandler,
			sysconfigHandler,
			notificationHandler,
		},
		Workers: []Worker{
			ident.authSvc.CleanupWorker(time.Hour),
			auditlogRecorder.Worker(),
			auditlog.NewCleanupWorkerDynamic(auditlogRepo, log, 24*time.Hour, policyAdapter.AuditLogRetention),
			taskBroker.Worker(),
			taskSvc.ReconcileJobsWorker(),
			taskSvc.CleanupArtifactsWorker(time.Hour),
			storageSvc.CleanupWorker(time.Hour),
			notificationBroker.Worker(),
			notificationSvc.CleanupWorkerDynamic(24*time.Hour, policyAdapter.NotificationRetention),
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
		Metrics:            m,
	}, nil
}

// wireRateLimiter selects the memory (single node) or PostgreSQL-backed (shared
// across replicas) token bucket backend from server.rate_limit_backend.
func wireRateLimiter(
	ctx context.Context,
	cfg *config.Config,
	pool *pgxpool.Pool,
	ipResolver *middleware.IPResolver,
	m *metrics.Metrics,
	log *slog.Logger,
	rps float64,
	burst int,
	keyPrefix string,
	runPGCleanup bool,
) (*middleware.RateLimiter, error) {
	switch cfg.Server.RateLimitBackend {
	case "postgres":
		var limiter *middleware.RateLimiter
		if runPGCleanup {
			limiter = middleware.NewPGSharedRateLimiter(ctx, pool, rps, burst, ipResolver, log)
		} else {
			limiter = middleware.NewPGSharedRateLimiterWithoutCleanup(pool, rps, burst, ipResolver, log)
		}
		return limiter.WithKeyPrefix(keyPrefix).WithMetrics(m), nil
	case "", "memory":
		limiter := middleware.NewRateLimiter(ctx, rps, burst, ipResolver)
		return limiter.WithKeyPrefix(keyPrefix).WithMetrics(m), nil
	default:
		return nil, fmt.Errorf("unsupported rate limit backend: %s", cfg.Server.RateLimitBackend)
	}
}
