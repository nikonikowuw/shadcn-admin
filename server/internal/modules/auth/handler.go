package auth

import (
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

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
	svc             *Service
	res             *httpx.Responder
	authCfg         config.AuthConfig
	authMW          func(http.Handler) http.Handler
	originCSRF      func(http.Handler) http.Handler
	authRateLimiter func(http.Handler) http.Handler
	clientIPFn      func(*http.Request) string
	oauth           *OAuthManager
	permMW          func(code string) func(http.Handler) http.Handler
}

// WithOAuthManager attaches an optional OAuth/OIDC manager to the auth handler.
func (h *Handler) WithOAuthManager(mgr *OAuthManager) *Handler {
	h.oauth = mgr
	return h
}

// WithPermissionMiddleware attaches RBAC permission guards for admin auth settings endpoints.
func (h *Handler) WithPermissionMiddleware(mw func(code string) func(http.Handler) http.Handler) *Handler {
	h.permMW = mw
	return h
}

// WithAuthRateLimiter attaches a stricter per-IP rate limiter to credential
// endpoints (/register, /login, /setup).
func (h *Handler) WithAuthRateLimiter(mw func(http.Handler) http.Handler) *Handler {
	h.authRateLimiter = mw
	return h
}

// WithClientIPResolver overrides client IP extraction (for trusted proxy setups)
// so session metadata and per-(email, IP) login backoff use the resolved client IP.
func (h *Handler) WithClientIPResolver(fn func(*http.Request) string) *Handler {
	h.clientIPFn = fn
	return h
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

	result, err := h.svc.Register(r.Context(), req, h.extractSessionMeta(r))
	if err != nil {
		return err
	}

	h.setRefreshCookie(w, result.RefreshToken, result.RefreshTTL)
	httpx.Created(w, result.Response)
	return nil
}

// Login handles POST /api/v1/auth/login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) error {
	req, err := httpx.BindJSON[LoginRequest](w, r)
	if err != nil {
		return err
	}

	result, err := h.svc.Login(r.Context(), req, h.extractSessionMeta(r))
	if err != nil {
		return err
	}

	h.setRefreshCookie(w, result.RefreshToken, result.RefreshTTL)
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

	result, err := h.svc.Refresh(r.Context(), cookie.Value, h.extractSessionMeta(r))
	if err != nil {
		// A stale token means another tab already received a fresh cookie within the
		// grace window; preserve that cookie instead of clearing the session. All
		// other failures invalidate the client-side cookie.
		if appErr, ok := apperr.As(err); !ok || appErr.Code != CodeRefreshStale {
			h.clearRefreshCookie(w)
		}
		return err
	}

	h.setRefreshCookie(w, result.RefreshToken, result.RefreshTTL)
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

// ListSessions handles GET /api/v1/auth/sessions.
func (h *Handler) ListSessions(w http.ResponseWriter, r *http.Request) error {
	p, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return errTokenInvalid()
	}

	sessions, err := h.svc.ListSessions(r.Context(), p.UserID, readRefreshCookie(r))
	if err != nil {
		return err
	}
	if sessions == nil {
		sessions = []ActiveSessionResponse{}
	}

	httpx.OK(w, SessionsResponse{Items: sessions})
	return nil
}

// RevokeSessions handles DELETE /api/v1/auth/sessions.
func (h *Handler) RevokeSessions(w http.ResponseWriter, r *http.Request) error {
	p, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return errTokenInvalid()
	}

	scope := strings.TrimSpace(r.URL.Query().Get("scope"))
	switch scope {
	case "", "all":
		if err := h.svc.RevokeUserSessions(r.Context(), p.UserID); err != nil {
			return err
		}
		h.clearRefreshCookie(w)
	case "others":
		if err := h.svc.RevokeOtherSessions(r.Context(), p.UserID, readRefreshCookie(r)); err != nil {
			return err
		}
	default:
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "scope", Tag: "oneof", Param: "all others"}})
	}

	httpx.NoContent(w)
	return nil
}

// UploadAvatar handles POST /api/v1/auth/me/avatar using streaming multipart parsing.
func (h *Handler) UploadAvatar(w http.ResponseWriter, r *http.Request) error {
	p, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return errTokenInvalid()
	}

	maxBytes := h.svc.MaxAvatarBytes(r.Context())
	if maxBytes <= 0 {
		maxBytes = 2 << 20
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+(1<<20))

	mr, err := r.MultipartReader()
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return errAvatarTooLarge()
		}
		return errAvatarInvalidMultipart(err)
	}

	for {
		part, nextErr := mr.NextPart()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			var maxErr *http.MaxBytesError
			if errors.As(nextErr, &maxErr) {
				return errAvatarTooLarge()
			}
			return errAvatarInvalidMultipart(nextErr)
		}
		if part.FormName() != "file" {
			if closeErr := part.Close(); closeErr != nil {
				return errAvatarInvalidMultipart(closeErr)
			}
			continue
		}
		user, uploadErr := h.svc.UpdateAvatar(r.Context(), p.UserID, part.FileName(), part)
		if closeErr := part.Close(); closeErr != nil && uploadErr == nil {
			return errAvatarInvalidMultipart(closeErr)
		}
		if uploadErr != nil {
			var maxErr *http.MaxBytesError
			if errors.As(uploadErr, &maxErr) {
				return errAvatarTooLarge()
			}
			return uploadErr
		}
		httpx.OK(w, user)
		return nil
	}
	return errAvatarMissing()
}

// DeleteAvatar handles DELETE /api/v1/auth/me/avatar.
func (h *Handler) DeleteAvatar(w http.ResponseWriter, r *http.Request) error {
	p, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return errTokenInvalid()
	}
	user, err := h.svc.DeleteAvatar(r.Context(), p.UserID)
	if err != nil {
		return err
	}
	httpx.OK(w, user)
	return nil
}

// RevokeSession handles DELETE /api/v1/auth/sessions/{id}.
func (h *Handler) RevokeSession(w http.ResponseWriter, r *http.Request) error {
	p, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		return errTokenInvalid()
	}

	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "id", Tag: "uuid"}})
	}

	revokedCurrent, err := h.svc.RevokeSession(r.Context(), p.UserID, sessionID, readRefreshCookie(r))
	if err != nil {
		return err
	}
	if revokedCurrent {
		h.clearRefreshCookie(w)
	}

	httpx.NoContent(w)
	return nil
}

func readRefreshCookie(r *http.Request) string {
	cookie, err := r.Cookie(RefreshCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (h *Handler) setRefreshCookie(w http.ResponseWriter, rawToken string, ttl time.Duration) {
	if ttl <= 0 {
		ttl = h.authCfg.RefreshTokenTTL
	}
	// #nosec G124 -- CookieSecure is validated true in production via config.Validate.
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    rawToken,
		Path:     refreshCookiePath,
		MaxAge:   int(ttl.Seconds()),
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

func (h *Handler) extractSessionMeta(r *http.Request) SessionMetadata {
	ip := ""
	if h.clientIPFn != nil {
		ip = strings.TrimSpace(h.clientIPFn(r))
	} else {
		ip = strings.TrimSpace(r.RemoteAddr)
		if host, _, err := net.SplitHostPort(ip); err == nil && host != "" {
			ip = host
		}
	}
	return SessionMetadata{
		UserAgent: truncateUTF8(r.UserAgent(), 512),
		IPAddress: ip,
	}
}

// truncateUTF8 cuts s to at most maxBytes without splitting a multi-byte UTF-8 rune,
// preventing PostgreSQL UTF-8 encoding errors (22021) on non-ASCII User-Agent headers.
func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	end := maxBytes
	for end > 0 && (s[end]&0xC0) == 0x80 {
		end--
	}
	return s[:end]
}
