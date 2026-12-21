package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/security"
)

// Authenticate verifies the Authorization: Bearer <jwt> header and injects security.Principal into r.Context().
func Authenticate(jwtMgr *security.JWTManager, res *httpx.Responder) func(http.Handler) http.Handler {
	return AuthenticateWithActiveCheck(jwtMgr, res, nil)
}

// AuthenticateWithActiveCheck verifies the JWT and, when activeCheck is provided,
// rejects disabled or deleted users before reaching auth-only handlers.
func AuthenticateWithActiveCheck(
	jwtMgr *security.JWTManager,
	res *httpx.Responder,
	activeCheck func(ctx context.Context, userID uuid.UUID) (bool, error),
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
			if authHeader == "" {
				res.WriteError(w, r, errTokenInvalid())
				return
			}

			scheme, tokenStr, found := strings.Cut(authHeader, " ")
			if !found || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(tokenStr) == "" {
				res.WriteError(w, r, errTokenInvalid())
				return
			}

			claims, err := jwtMgr.ParseAccessToken(strings.TrimSpace(tokenStr))
			if err != nil {
				if errors.Is(err, jwt.ErrTokenExpired) {
					res.WriteError(w, r, errTokenExpired())
					return
				}
				res.WriteError(w, r, errTokenInvalid())
				return
			}

			if activeCheck != nil {
				active, checkErr := activeCheck(r.Context(), claims.UserID)
				if checkErr != nil {
					res.WriteError(w, r, checkErr)
					return
				}
				if !active {
					res.WriteError(w, r, errTokenInvalid())
					return
				}
			}

			ctx := security.WithPrincipal(r.Context(), security.Principal{
				UserID: claims.UserID,
				Role:   claims.Role,
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// PermissionChecker verifies whether a user holds a given permission code.
type PermissionChecker interface {
	HasPermission(ctx context.Context, userID uuid.UUID, code string) (bool, error)
}

// RequirePermission enforces that the authenticated principal holds the specified permission code.
func RequirePermission(checker PermissionChecker, res *httpx.Responder, code string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal, ok := security.PrincipalFromContext(r.Context())
			if !ok {
				res.WriteError(w, r, apperr.Unauthorized(apperr.CodeUnauthorized, "authentication required"))
				return
			}
			allowed, err := checker.HasPermission(r.Context(), principal.UserID, code)
			if err != nil {
				res.WriteError(w, r, err)
				return
			}
			if !allowed {
				res.WriteError(w, r, apperr.Forbidden(apperr.CodeForbidden, "insufficient permissions"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireAnyPermission allows requests whose principal holds at least one of the listed permission codes.
func RequireAnyPermission(checker PermissionChecker, res *httpx.Responder, codes ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal, ok := security.PrincipalFromContext(r.Context())
			if !ok {
				res.WriteError(w, r, apperr.Unauthorized(apperr.CodeUnauthorized, "authentication required"))
				return
			}
			if anyChecker, ok := checker.(interface {
				HasAnyPermission(ctx context.Context, userID uuid.UUID, codes ...string) (bool, error)
			}); ok {
				allowed, err := anyChecker.HasAnyPermission(r.Context(), principal.UserID, codes...)
				if err != nil {
					res.WriteError(w, r, err)
					return
				}
				if allowed {
					next.ServeHTTP(w, r)
					return
				}
				res.WriteError(w, r, apperr.Forbidden(apperr.CodeForbidden, "insufficient permissions"))
				return
			}
			for _, code := range codes {
				allowed, err := checker.HasPermission(r.Context(), principal.UserID, code)
				if err != nil {
					res.WriteError(w, r, err)
					return
				}
				if allowed {
					next.ServeHTTP(w, r)
					return
				}
			}
			res.WriteError(w, r, apperr.Forbidden(apperr.CodeForbidden, "insufficient permissions"))
		})
	}
}
