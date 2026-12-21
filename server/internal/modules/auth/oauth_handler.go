package auth

import (
	"crypto/subtle"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"tianshu/server/internal/modules/auth/oauthp"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
)

// OAuthProviders handles GET /api/v1/auth/oauth/providers.
// It returns an empty list when OAuth is disabled so the login UI stays clean without errors.
func (h *Handler) OAuthProviders(w http.ResponseWriter, r *http.Request) error {
	items, err := h.oauth.ProvidersContext(r.Context())
	if err != nil {
		return err
	}
	httpx.OK(w, OAuthProvidersResponse{
		Items: items,
	})
	return nil
}

// OAuthStart handles GET /api/v1/auth/oauth/{provider}/start.
func (h *Handler) OAuthStart(w http.ResponseWriter, r *http.Request) error {
	enabled, err := h.oauth.EnabledContext(r.Context())
	if err != nil {
		return err
	}
	if !enabled {
		return errOAuthDisabled()
	}
	providerID := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "provider")))
	provider, ok, err := h.oauth.LookupContext(r.Context(), providerID)
	if err != nil {
		return err
	}
	if !ok {
		return errOAuthProviderNotFound()
	}

	state, err := randomBase64URL(32)
	if err != nil {
		return apperr.Internal(err)
	}
	codeVerifier, err := randomBase64URL(32)
	if err != nil {
		return apperr.Internal(err)
	}
	nonce, err := randomBase64URL(32)
	if err != nil {
		return apperr.Internal(err)
	}

	redirectPath := sanitizeOAuthRedirectPath(r.URL.Query().Get("redirect"))
	payload := oauthStatePayload{
		State:        state,
		Provider:     providerID,
		CodeVerifier: codeVerifier,
		Nonce:        nonce,
		Redirect:     redirectPath,
		ExpiresAt:    time.Now().UTC().Add(oauthStateTTL).Unix(),
	}
	sealed, err := sealOAuthState(&payload, h.authCfg.JWTSecret)
	if err != nil {
		return apperr.Internal(err)
	}

	authURL, err := provider.AuthURL(r.Context(), oauthp.AuthOptions{
		State:        state,
		CodeVerifier: codeVerifier,
		Nonce:        nonce,
	})
	if err != nil {
		return errOAuthFailed(err)
	}

	h.setOAuthStateCookie(w, sealed)
	http.Redirect(w, r, authURL, http.StatusFound)
	return nil
}

// OAuthCallback handles GET /api/v1/auth/oauth/{provider}/callback.
// Because callbacks are cross-site top-level GET navigations, CSRF protection relies on
// the signed one-time state cookie rather than OriginCSRF.
func (h *Handler) OAuthCallback(w http.ResponseWriter, r *http.Request) error {
	h.clearOAuthStateCookie(w)

	redirectErr := func(code string) error {
		http.Redirect(w, r, h.oauth.SignInErrorURL(code), http.StatusFound)
		return nil
	}

	enabled, err := h.oauth.EnabledContext(r.Context())
	if err != nil {
		return redirectErr(CodeOAuthFailed)
	}
	if !enabled {
		return redirectErr(CodeOAuthDisabled)
	}

	providerID := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "provider")))
	provider, ok, err := h.oauth.LookupContext(r.Context(), providerID)
	if err != nil {
		return redirectErr(CodeOAuthFailed)
	}
	if !ok {
		return redirectErr(CodeOAuthProviderNotFound)
	}

	cookie, err := r.Cookie(OAuthStateCookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return redirectErr(CodeOAuthStateInvalid)
	}
	payload, err := openOAuthState(cookie.Value, h.authCfg.JWTSecret, time.Now().UTC())
	if err != nil {
		return redirectErr(CodeOAuthStateInvalid)
	}
	if payload.Provider != providerID {
		return redirectErr(CodeOAuthStateInvalid)
	}

	queryState := r.URL.Query().Get("state")
	if queryState == "" || subtle.ConstantTimeCompare([]byte(queryState), []byte(payload.State)) != 1 {
		return redirectErr(CodeOAuthStateInvalid)
	}

	if upstreamErr := strings.TrimSpace(r.URL.Query().Get("error")); upstreamErr != "" {
		if upstreamErr == "access_denied" {
			return redirectErr(CodeOAuthCancelled)
		}
		return redirectErr(CodeOAuthFailed)
	}

	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		return redirectErr(CodeOAuthFailed)
	}

	identity, err := provider.Exchange(r.Context(), code, payload.CodeVerifier, payload.Nonce)
	if err != nil {
		return redirectErr(CodeOAuthFailed)
	}

	result, err := h.svc.CompleteOAuthLogin(r.Context(), identity, h.extractSessionMeta(r))
	if err != nil {
		if appErr, ok := apperr.As(err); ok {
			return redirectErr(appErr.Code)
		}
		return redirectErr(CodeOAuthFailed)
	}

	h.setRefreshCookie(w, result.RefreshToken, result.RefreshTTL)
	http.Redirect(w, r, h.oauth.FrontendURL(payload.Redirect), http.StatusFound)
	return nil
}

func (h *Handler) setOAuthStateCookie(w http.ResponseWriter, value string) {
	// #nosec G124 -- CookieSecure is validated true in production via config.Validate.
	http.SetCookie(w, &http.Cookie{
		Name:     OAuthStateCookieName,
		Value:    value,
		Path:     oauthStateCookiePath,
		MaxAge:   int(oauthStateTTL.Seconds()),
		HttpOnly: true,
		Secure:   h.authCfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearOAuthStateCookie(w http.ResponseWriter) {
	// #nosec G124 -- CookieSecure is validated true in production via config.Validate.
	http.SetCookie(w, &http.Cookie{
		Name:     OAuthStateCookieName,
		Value:    "",
		Path:     oauthStateCookiePath,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   h.authCfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}
