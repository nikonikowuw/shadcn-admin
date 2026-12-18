package auth

import (
	"net"
	"net/http"
	"strings"
	"time"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/security"
)

// RefreshCookieName is the HttpOnly cookie carrying the opaque refresh token.
const RefreshCookieName = "tianshu_refresh_token"

const refreshCookiePath = "/api/v1/auth"

// Handler exposes HTTP endpoints for the auth module.
type Handler struct {
	svc        *Service
	res        *httpx.Responder
	authCfg    config.AuthConfig
	authMW     func(http.Handler) http.Handler
	originCSRF func(http.Handler) http.Handler
}

// NewHandler creates an auth HTTP handler.
func NewHandler(
	svc *Service,
	res *httpx.Responder,
	authCfg config.AuthConfig,
	authMW func(http.Handler) http.Handler,
	originCSRF func(http.Handler) http.Handler,
) *Handler {
	return &Handler{
		svc:        svc,
		res:        res,
		authCfg:    authCfg,
		authMW:     authMW,
		originCSRF: originCSRF,
	}
}

// Register handles POST /api/v1/auth/register.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) error {
	req, err := httpx.BindJSON[RegisterRequest](w, r)
	if err != nil {
		return err
	}

	result, err := h.svc.Register(r.Context(), req, extractSessionMeta(r))
	if err != nil {
		return err
	}

	h.setRefreshCookie(w, result.RefreshToken)
	httpx.Created(w, result.Response)
	return nil
}

// Login handles POST /api/v1/auth/login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) error {
	req, err := httpx.BindJSON[LoginRequest](w, r)
	if err != nil {
		return err
	}

	result, err := h.svc.Login(r.Context(), req, extractSessionMeta(r))
	if err != nil {
		return err
	}

	h.setRefreshCookie(w, result.RefreshToken)
	httpx.OK(w, result.Response)
	return nil
}

// Refresh handles POST /api/v1/auth/refresh.
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) error {
	cookie, err := r.Cookie(RefreshCookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		h.clearRefreshCookie(w)
		return errRefreshInvalid()
	}

	result, err := h.svc.Refresh(r.Context(), cookie.Value, extractSessionMeta(r))
	if err != nil {
		// A stale token means another tab already received a fresh cookie within the
		// grace window; preserve that cookie instead of clearing the session. All
		// other failures invalidate the client-side cookie.
		if appErr, ok := apperr.As(err); !ok || appErr.Code != CodeRefreshStale {
			h.clearRefreshCookie(w)
		}
		return err
	}

	h.setRefreshCookie(w, result.RefreshToken)
	httpx.OK(w, result.Response)
	return nil
}

// Logout handles POST /api/v1/auth/logout.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) error {
	if cookie, err := r.Cookie(RefreshCookieName); err == nil && cookie.Value != "" {
		if err := h.svc.Logout(r.Context(), cookie.Value); err != nil {
			return err
		}
	}
	h.clearRefreshCookie(w)
	httpx.NoContent(w)
	return nil
}

// SetupStatus handles GET /api/v1/auth/setup-status.
func (h *Handler) SetupStatus(w http.ResponseWriter, r *http.Request) error {
	resp, err := h.svc.GetSetupStatus(r.Context())
	if err != nil {
		return err
	}
	httpx.OK(w, resp)
	return nil
}

// Setup handles POST /api/v1/auth/setup.
func (h *Handler) Setup(w http.ResponseWriter, r *http.Request) error {
	req, err := httpx.BindJSON[SetupRequest](w, r)
	if err != nil {
		return err
	}
	u, err := h.svc.Setup(r.Context(), req)
	if err != nil {
		return err
	}
	httpx.Created(w, u)
	return nil
}

// Me handles GET /api/v1/auth/me.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) error {
	p, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return errTokenInvalid()
	}

	user, err := h.svc.GetMe(r.Context(), p.UserID)
	if err != nil {
		return err
	}

	httpx.OK(w, user)
	return nil
}

// UpdateMe handles PATCH /api/v1/auth/me.
func (h *Handler) UpdateMe(w http.ResponseWriter, r *http.Request) error {
	p, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return errTokenInvalid()
	}

	req, err := httpx.BindJSON[UpdateMeRequest](w, r)
	if err != nil {
		return err
	}

	user, err := h.svc.UpdateMe(r.Context(), p.UserID, req)
	if err != nil {
		return err
	}

	httpx.OK(w, user)
	return nil
}

// ChangePassword handles PUT /api/v1/auth/me/password.
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) error {
	p, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return errTokenInvalid()
	}

	req, err := httpx.BindJSON[ChangePasswordRequest](w, r)
	if err != nil {
		return err
	}

	if err := h.svc.ChangePassword(r.Context(), p.UserID, req); err != nil {
		return err
	}

	h.clearRefreshCookie(w)
	httpx.NoContent(w)
	return nil
}

func (h *Handler) setRefreshCookie(w http.ResponseWriter, rawToken string) {
	// #nosec G124 -- CookieSecure is validated true in production via config.Validate.
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    rawToken,
		Path:     refreshCookiePath,
		MaxAge:   int(h.authCfg.RefreshTokenTTL.Seconds()),
		HttpOnly: true,
		Secure:   h.authCfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearRefreshCookie(w http.ResponseWriter) {
	// #nosec G124 -- CookieSecure is validated true in production via config.Validate.
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    "",
		Path:     refreshCookiePath,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   h.authCfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func extractSessionMeta(r *http.Request) SessionMetadata {
	ip := strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(ip); err == nil && host != "" {
		ip = host
	}
	ua := r.UserAgent()
	if len(ua) > 512 {
		ua = ua[:512]
	}
	return SessionMetadata{
		UserAgent: ua,
		IPAddress: ip,
	}
}
