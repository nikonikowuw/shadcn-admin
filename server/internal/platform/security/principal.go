package security

import (
	"context"

	"github.com/google/uuid"
)

// Built-in authorization roles shared across modules without cross-module imports.
const (
	RoleUser  = "user"
	RoleAdmin = "admin"
)

type principalCtxKey struct{}

// Principal identifies the authenticated caller stored in request context.
type Principal struct {
	UserID uuid.UUID
	Role   string
}

// WithPrincipal attaches p to ctx.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalCtxKey{}, p)
}

// PrincipalFromContext retrieves the authenticated Principal from ctx.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	if ctx == nil {
		return Principal{}, false
	}
	p, ok := ctx.Value(principalCtxKey{}).(Principal)
	return p, ok
}
