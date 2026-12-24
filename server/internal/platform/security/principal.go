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

type (
	principalCtxKey     struct{}
	principalSlotCtxKey struct{}
)

// PermissionChecker verifies whether a user holds a given RBAC permission code.
// Modules depend on this narrow contract instead of re-declaring it locally.
type PermissionChecker interface {
	HasPermission(ctx context.Context, userID uuid.UUID, code string) (bool, error)
}

// Principal identifies the authenticated caller stored in request context.
type Principal struct {
	UserID uuid.UUID
	Role   string
}

// PrincipalSlot allows outer middleware (such as audit logging) to observe the
// authenticated Principal set by inner auth middleware without coupling to JWT logic.
type PrincipalSlot struct {
	principal Principal
	set       bool
}

// Get returns the recorded Principal if one was set during request handling.
func (s *PrincipalSlot) Get() (Principal, bool) {
	if s == nil || !s.set {
		return Principal{}, false
	}
	return s.principal, true
}

// WithPrincipalSlot attaches a mutable PrincipalSlot to ctx for outer middleware observation.
func WithPrincipalSlot(ctx context.Context) (context.Context, *PrincipalSlot) {
	slot := &PrincipalSlot{}
	return context.WithValue(ctx, principalSlotCtxKey{}, slot), slot
}

// WithPrincipal attaches p to ctx and populates any ancestor PrincipalSlot.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	if ctx != nil {
		if slot, ok := ctx.Value(principalSlotCtxKey{}).(*PrincipalSlot); ok && slot != nil {
			slot.principal = p
			slot.set = true
		}
	}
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
