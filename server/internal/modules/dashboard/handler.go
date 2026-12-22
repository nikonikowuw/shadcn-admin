package dashboard

import (
	"net/http"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/security"
)

// Handler serves system overview aggregation HTTP endpoints.
type Handler struct {
	svc       *Service
	perms     security.PermissionChecker
	res       *httpx.Responder
	authMW    func(http.Handler) http.Handler
	permAnyMW func(...string) func(http.Handler) http.Handler
}

// NewHandler constructs a dashboard HTTP handler.
func NewHandler(
	svc *Service,
	perms security.PermissionChecker,
	res *httpx.Responder,
	authMW func(http.Handler) http.Handler,
	permAnyMW func(...string) func(http.Handler) http.Handler,
) *Handler {
	return &Handler{
		svc:       svc,
		perms:     perms,
		res:       res,
		authMW:    authMW,
		permAnyMW: permAnyMW,
	}
}

// Overview handles GET /api/v1/dashboard/overview.
func (h *Handler) Overview(w http.ResponseWriter, r *http.Request) error {
	q, err := httpx.BindQuery[OverviewQuery](r)
	if err != nil {
		return err
	}

	principal, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return apperr.Unauthorized(apperr.CodeUnauthorized, "authentication required")
	}

	canReadUsers, err := h.perms.HasPermission(r.Context(), principal.UserID, "user:read")
	if err != nil {
		return err
	}
	canReadAuditLogs, err := h.perms.HasPermission(r.Context(), principal.UserID, "audit_log:read")
	if err != nil {
		return err
	}

	resp, err := h.svc.GetOverview(r.Context(), q.Days, q.TZ, Scope{
		CanReadUsers:     canReadUsers,
		CanReadAuditLogs: canReadAuditLogs,
	})
	if err != nil {
		return err
	}
	httpx.OK(w, resp)
	return nil
}
