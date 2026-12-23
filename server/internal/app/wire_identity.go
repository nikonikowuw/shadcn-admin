package app

import (
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"tianshu/server/internal/modules/apikey"
	"tianshu/server/internal/modules/auth"
	"tianshu/server/internal/modules/permission"
	"tianshu/server/internal/modules/role"
	"tianshu/server/internal/modules/user"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/security"
)

// identity groups the authentication and RBAC slice plus the middlewares other
// modules reuse (permMW / permAnyMW) and the dependencies between them.
type identity struct {
	authRepo          *auth.Repo
	authSvc           *auth.Service
	roleSvc           *role.Service
	userSvc           *user.Service
	apikeySvc         *apikey.Service
	authHandler       *auth.Handler
	permissionHandler RouteRegistrar
	roleHandler       RouteRegistrar
	userHandler       RouteRegistrar
	apikeyHandler     RouteRegistrar
	permMW            func(code string) func(http.Handler) http.Handler
	permAnyMW         func(codes ...string) func(http.Handler) http.Handler
}

// wireIdentity constructs auth, permission, role, user, and apikey modules.
func wireIdentity(
	pool *pgxpool.Pool,
	cfg *config.Config,
	log *slog.Logger,
	jwtMgr *security.JWTManager,
	res *httpx.Responder,
	authMW func(http.Handler) http.Handler,
	originCSRF func(http.Handler) http.Handler,
) identity {
	authRepo := auth.NewRepo(pool)
	authSvc := auth.NewService(authRepo, jwtMgr, cfg.Auth, log)
	authHandler := auth.NewHandler(authSvc, res, cfg.Auth, authMW, originCSRF)

	permMW := func(code string) func(http.Handler) http.Handler {
		return auth.RequirePermission(authSvc, res, code)
	}
	authHandler.WithPermissionMiddleware(permMW)
	permAnyMW := func(codes ...string) func(http.Handler) http.Handler {
		return auth.RequireAnyPermission(authSvc, res, codes...)
	}

	permissionRepo := permission.NewRepo(pool)
	permissionSvc := permission.NewService(permissionRepo)
	permissionHandler := permission.NewHandler(permissionSvc, res, authMW, permMW, permAnyMW)

	roleRepo := role.NewRepo(pool)
	roleSvc := role.NewService(roleRepo).
		WithPermissionCeiling(authSvc.ListUserPermissionCodes)
	roleHandler := role.NewHandler(roleSvc, res, authMW, permMW)

	userRepo := user.NewRepo(pool)
	userSvc := user.NewService(userRepo).WithPrivilegeGuard(authSvc.IsSuperAdmin)
	userHandler := user.NewHandler(userSvc, res, authMW, permMW)

	apikeyRepo := apikey.NewRepository(pool)
	apikeySvc := apikey.NewService(apikeyRepo)
	apikeyHandler := apikey.NewHandler(apikeySvc, authSvc, res, authMW)

	userSvc.WithSessionRevokeHooks(authSvc.RevokeUserSessions)

	return identity{
		authRepo:          authRepo,
		authSvc:           authSvc,
		roleSvc:           roleSvc,
		userSvc:           userSvc,
		apikeySvc:         apikeySvc,
		authHandler:       authHandler,
		permissionHandler: permissionHandler,
		roleHandler:       roleHandler,
		userHandler:       userHandler,
		apikeyHandler:     apikeyHandler,
		permMW:            permMW,
		permAnyMW:         permAnyMW,
	}
}
