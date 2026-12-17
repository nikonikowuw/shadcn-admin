package auth

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/golang-jwt/jwt/v5"

	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/security"
)

// Authenticate verifies the Authorization: Bearer <jwt> header and injects security.Principal into r.Context().
func Authenticate(jwtMgr *security.JWTManager, res *httpx.Responder) func(http.Handler) http.Handler {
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

			ctx := security.WithPrincipal(r.Context(), security.Principal{
				UserID: claims.UserID,
				Role:   claims.Role,
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRole allows only authenticated principals whose role is listed in allowedRoles.
func RequireRole(res *httpx.Responder, allowedRoles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := security.PrincipalFromContext(r.Context())
			if !ok {
				res.WriteError(w, r, errTokenInvalid())
				return
			}
			if !slices.Contains(allowedRoles, p.Role) {
				res.WriteError(w, r, errForbiddenRole())
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
