// Package mcp exposes read-only Model Context Protocol (MCP) tools over Streamable HTTP.
package mcp

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/apikey"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/security"
)

type scopesContextKey struct{}

func withScopes(ctx context.Context, scopes []string) context.Context {
	return context.WithValue(ctx, scopesContextKey{}, scopes)
}

func scopesFromContext(ctx context.Context) ([]string, bool) {
	scopes, ok := ctx.Value(scopesContextKey{}).([]string)
	return scopes, ok
}

// APIKeyValidator validates raw personal API keys.
type APIKeyValidator interface {
	ValidateRawKey(ctx context.Context, rawKey string) (apikey.ValidatedKey, error)
}

// PermissionChecker verifies whether a user holds a given permission code.
type PermissionChecker interface {
	HasPermission(ctx context.Context, userID uuid.UUID, code string) (bool, error)
}

// AuthenticateMCP accepts either a personal API key (sk_admin_...) or a Bearer JWT.
func AuthenticateMCP(jwtMgr *security.JWTManager, keyValidator APIKeyValidator, res *httpx.Responder) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
			if authHeader == "" {
				res.WriteError(w, r, apperr.Unauthorized(apperr.CodeUnauthorized, "authentication required"))
				return
			}

			scheme, tokenStr, found := strings.Cut(authHeader, " ")
			tokenStr = strings.TrimSpace(tokenStr)
			if !found || !strings.EqualFold(scheme, "Bearer") || tokenStr == "" {
				res.WriteError(w, r, apperr.Unauthorized(apperr.CodeUnauthorized, "invalid authorization header"))
				return
			}

			if strings.HasPrefix(tokenStr, apikey.KeyPrefix) {
				vk, err := keyValidator.ValidateRawKey(r.Context(), tokenStr)
				if err != nil {
					res.WriteError(w, r, err)
					return
				}
				ctx := security.WithPrincipal(r.Context(), security.Principal{
					UserID: vk.UserID,
				})
				ctx = withScopes(ctx, vk.Scopes)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			claims, err := jwtMgr.ParseAccessToken(tokenStr)
			if err != nil {
				res.WriteError(w, r, apperr.Unauthorized(apperr.CodeUnauthorized, "invalid or expired token"))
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

func checkToolPermission(ctx context.Context, checker PermissionChecker, code string) error {
	principal, ok := security.PrincipalFromContext(ctx)
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "authentication required")
	}

	if scopes, hasScopes := scopesFromContext(ctx); hasScopes {
		if !slices.Contains(scopes, "*") && !slices.Contains(scopes, code) {
			return apperr.Forbidden(apperr.CodeForbidden, "api key scope does not allow "+code)
		}
	}

	allowed, err := checker.HasPermission(ctx, principal.UserID, code)
	if err != nil {
		return err
	}
	if !allowed {
		return apperr.Forbidden(apperr.CodeForbidden, "insufficient permissions: "+code)
	}
	return nil
}
