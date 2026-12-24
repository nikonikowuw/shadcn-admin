package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tianshu/server/internal/modules"
	"tianshu/server/internal/modules/auth/internal/authdb"
	"tianshu/server/internal/modules/auth/oauthp"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/security"
)

type stubOAuthProvider struct {
	typ      string
	authURL  string
	identity oauthp.Identity
	err      error
}

func (s *stubOAuthProvider) Type() string { return s.typ }
func (s *stubOAuthProvider) AuthURL(_ context.Context, opts oauthp.AuthOptions) (string, error) {
	return s.authURL + "?state=" + url.QueryEscape(opts.State), nil
}

func (s *stubOAuthProvider) Exchange(_ context.Context, _, _, _ string) (oauthp.Identity, error) {
	if s.err != nil {
		return oauthp.Identity{}, s.err
	}
	return s.identity, nil
}

type stubPolicy struct {
	regEnabled bool
}

func (p stubPolicy) RegistrationEnabled(_ context.Context) (bool, error) { return p.regEnabled, nil }
func (p stubPolicy) PasswordMinLength(_ context.Context) (int, error)    { return 8, nil }
func (p stubPolicy) PasswordPolicy(_ context.Context) (security.PasswordPolicy, error) {
	return security.PasswordPolicy{MinLength: 8}, nil
}
func (p stubPolicy) AllowedEmailDomains(_ context.Context) ([]string, error) { return nil, nil }
func (p stubPolicy) LoginGuardPolicy(_ context.Context) LoginGuardPolicy     { return LoginGuardPolicy{} }
func (p stubPolicy) RefreshTokenTTL(_ context.Context) time.Duration         { return 0 }
func (p stubPolicy) SessionTTLDisplay(_ context.Context) string              { return "7d" }

func TestSanitizeOAuthRedirectPath(t *testing.T) {
	cases := map[string]string{
		"":                        "/",
		"/dashboard":              "/dashboard",
		"/tasks?page=2":           "/tasks?page=2",
		"//evil.com":              "/",
		"https://evil.com/phish":  "/",
		"/ok\\evil":               "/",
		"/bad\r\nSet-Cookie: x=1": "/",
		"javascript:alert(1)":     "/",
	}
	for input, want := range cases {
		if got := sanitizeOAuthRedirectPath(input); got != want {
			t.Errorf("sanitizeOAuthRedirectPath(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestOAuthStateSealAndOpen(t *testing.T) {
	secret := "0123456789abcdef0123456789abcdef"
	now := time.Now().UTC()
	payload := oauthStatePayload{
		State:        "st",
		Provider:     "github",
		CodeVerifier: "ver",
		Nonce:        "non",
		Redirect:     "/dashboard",
		ExpiresAt:    now.Add(5 * time.Minute).Unix(),
	}

	sealed, err := sealOAuthState(&payload, secret)
	if err != nil {
		t.Fatalf("sealOAuthState: %v", err)
	}
	opened, err := openOAuthState(sealed, secret, now)
	if err != nil {
		t.Fatalf("openOAuthState: %v", err)
	}
	if opened != payload {
		t.Fatalf("round-trip mismatch: got %+v want %+v", opened, payload)
	}
	if _, err := openOAuthState(sealed, "wrong-secret-0123456789abcdef012345", now); err == nil {
		t.Fatal("expected signature failure with wrong secret")
	}
	if _, err := openOAuthState(sealed, secret, now.Add(10*time.Minute)); err == nil {
		t.Fatal("expected expiration failure")
	}
}

func TestServiceCompleteOAuthLogin(t *testing.T) {
	t.Run("existing linked active user signs in", func(t *testing.T) {
		uid := uuid.New()
		store := &stubAuthStore{
			oauthUser: authdb.User{ID: uid, Email: "alice@example.com", DisplayName: "Alice", Status: "active"},
		}
		svc, _ := newUnitAuthService(t, store)

		res, err := svc.CompleteOAuthLogin(context.Background(), oauthp.Identity{
			Provider: "github", Subject: "1001",
		}, SessionMetadata{})
		if err != nil {
			t.Fatalf("CompleteOAuthLogin: %v", err)
		}
		if res.Response.User.ID != uid || res.RefreshToken == "" || store.createdToken == nil {
			t.Fatalf("unexpected session result: %+v", res)
		}
	})

	t.Run("disabled linked user rejected", func(t *testing.T) {
		store := &stubAuthStore{
			oauthUser: authdb.User{ID: uuid.New(), Status: "disabled"},
		}
		svc, _ := newUnitAuthService(t, store)

		_, err := svc.CompleteOAuthLogin(context.Background(), oauthp.Identity{
			Provider: "github", Subject: "1001",
		}, SessionMetadata{})
		appErr, ok := apperr.As(err)
		if !ok || appErr.Code != CodeInvalidCredentials {
			t.Fatalf("expected AUTH_INVALID_CREDENTIALS, got %v", err)
		}
	})

	t.Run("new user created passwordless when initialized and verified", func(t *testing.T) {
		store := &stubAuthStore{
			oauthUserErr:    apperr.NotFound("", "missing"),
			userByEmailEr:   apperr.NotFound("", "missing"),
			superAdminCount: 1,
		}
		svc, _ := newUnitAuthService(t, store)
		svc.WithPolicyReader(stubPolicy{regEnabled: true})

		res, err := svc.CompleteOAuthLogin(context.Background(), oauthp.Identity{
			Provider:      "google",
			Subject:       "google-sub-1",
			Email:         "NewUser@Example.com",
			EmailVerified: true,
			DisplayName:   "New User",
		}, SessionMetadata{})
		if err != nil {
			t.Fatalf("CompleteOAuthLogin: %v", err)
		}
		if store.createdUser == nil || store.createdUser.PasswordHash != nil {
			t.Fatalf("expected passwordless user creation, got %+v", store.createdUser)
		}
		if store.createdUser.Email != "newuser@example.com" || store.createdIdentity == nil || store.createdIdentity.Provider != "google" {
			t.Fatalf("unexpected created user/identity: user=%+v id=%+v", store.createdUser, store.createdIdentity)
		}
		if res.Response.AccessToken == "" {
			t.Fatal("expected access token")
		}
	})

	t.Run("rejects unverified email, existing email, disabled registration, and uninitialized system", func(t *testing.T) {
		baseStore := func() *stubAuthStore {
			return &stubAuthStore{
				oauthUserErr:    apperr.NotFound("", "missing"),
				userByEmailEr:   apperr.NotFound("", "missing"),
				superAdminCount: 1,
			}
		}

		// Uninitialized
		st := baseStore()
		st.superAdminCount = 0
		svc, _ := newUnitAuthService(t, st)
		_, err := svc.CompleteOAuthLogin(context.Background(), oauthp.Identity{
			Provider: "github", Subject: "1", Email: "a@example.com", EmailVerified: true,
		}, SessionMetadata{})
		if appErr, ok := apperr.As(err); !ok || appErr.Code != CodeOAuthNotInitialized {
			t.Fatalf("expected AUTH_OAUTH_NOT_INITIALIZED, got %v", err)
		}

		// Registration disabled
		st = baseStore()
		svc, _ = newUnitAuthService(t, st)
		svc.WithPolicyReader(stubPolicy{regEnabled: false})
		_, err = svc.CompleteOAuthLogin(context.Background(), oauthp.Identity{
			Provider: "github", Subject: "1", Email: "a@example.com", EmailVerified: true,
		}, SessionMetadata{})
		if appErr, ok := apperr.As(err); !ok || appErr.Code != CodeRegistrationDisabled {
			t.Fatalf("expected AUTH_REGISTRATION_DISABLED, got %v", err)
		}

		// Unverified email
		st = baseStore()
		svc, _ = newUnitAuthService(t, st)
		_, err = svc.CompleteOAuthLogin(context.Background(), oauthp.Identity{
			Provider: "github", Subject: "1", Email: "a@example.com", EmailVerified: false,
		}, SessionMetadata{})
		if appErr, ok := apperr.As(err); !ok || appErr.Code != CodeOAuthEmailUnverified {
			t.Fatalf("expected AUTH_OAUTH_EMAIL_UNVERIFIED, got %v", err)
		}

		// Existing local email collision
		st = baseStore()
		st.userByEmailEr = nil
		st.userByEmail = authdb.User{ID: uuid.New(), Email: "a@example.com", Status: "active"}
		svc, _ = newUnitAuthService(t, st)
		_, err = svc.CompleteOAuthLogin(context.Background(), oauthp.Identity{
			Provider: "github", Subject: "1", Email: "a@example.com", EmailVerified: true,
		}, SessionMetadata{})
		if appErr, ok := apperr.As(err); !ok || appErr.Code != CodeOAuthAccountExists {
			t.Fatalf("expected AUTH_OAUTH_ACCOUNT_EXISTS, got %v", err)
		}
	})
}

func TestServiceLoginPasswordlessUserRejectedSafely(t *testing.T) {
	store := &stubAuthStore{
		userByEmail: authdb.User{
			ID:           uuid.New(),
			Email:        "oauth-only@example.com",
			PasswordHash: nil,
			Status:       "active",
		},
	}
	svc, _ := newUnitAuthService(t, store)

	// First failure returns invalid credentials and records a login failure.
	_, err := svc.Login(context.Background(), LoginRequest{Email: "oauth-only@example.com", Password: "any"}, SessionMetadata{IPAddress: "203.0.113.10"})
	if appErr, ok := apperr.As(err); !ok || appErr.Code != CodeInvalidCredentials {
		t.Fatalf("expected AUTH_INVALID_CREDENTIALS for passwordless account, got %v", err)
	}

	// Repeated attempts must eventually hit rate limit so OAuth-only accounts cannot bypass lockout.
	hitLimit := false
	for range 20 {
		_, err = svc.Login(context.Background(), LoginRequest{Email: "oauth-only@example.com", Password: "any"}, SessionMetadata{IPAddress: "203.0.113.10"})
		if appErr, ok := apperr.As(err); ok && appErr.Code == apperr.CodeRateLimited {
			hitLimit = true
			break
		}
	}
	if !hitLimit {
		t.Fatal("expected repeated password login attempts on passwordless account to trigger rate limit")
	}
}

func TestOAuthHTTPFlow(t *testing.T) {
	store := &stubAuthStore{
		oauthUserErr:    apperr.NotFound("", "missing"),
		userByEmailEr:   apperr.NotFound("", "missing"),
		superAdminCount: 1,
	}
	svc, _ := newUnitAuthService(t, store)

	platformBundles, _ := i18n.DefaultBundles()
	moduleBundles, _ := modules.LocaleBundles("auth")
	cat, _ := i18n.NewCatalog(append(platformBundles, moduleBundles...)...)
	res := httpx.NewResponder(nil, cat)

	authCfg := config.AuthConfig{
		JWTSecret:       "0123456789abcdef0123456789abcdef",
		JWTIssuer:       "tianshu",
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 24 * time.Hour,
		CookieSecure:    false,
	}

	stub := &stubOAuthProvider{
		typ:     "github",
		authURL: "https://github.example/authorize",
		identity: oauthp.Identity{
			Provider:      "github",
			Subject:       "777",
			Email:         "dev@example.com",
			EmailVerified: true,
			DisplayName:   "Dev User",
		},
	}
	builder := func(_ context.Context, _ *oauthp.ProviderConfig) (oauthp.Provider, error) {
		return stub, nil
	}
	mgr, err := NewOAuthManager(context.Background(), &config.OAuthConfig{
		Enabled:              true,
		CallbackBaseURL:      "http://localhost:8080",
		FrontendRedirectBase: "/",
		Providers: map[string]config.OAuthProviderConfig{
			"github": {Enabled: true, Type: "github", DisplayName: "GitHub", ClientID: "c", ClientSecret: "s"},
		},
	}, builder, nil)
	if err != nil {
		t.Fatalf("NewOAuthManager: %v", err)
	}

	h := NewHandler(svc, res, authCfg, func(next http.Handler) http.Handler { return next }, nil).WithOAuthManager(mgr)
	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) { h.RegisterRoutes(r) })

	// 1. List providers
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/providers", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on providers list, got %d: %s", rec.Code, rec.Body.String())
	}
	var listResp OAuthProvidersResponse
	if unmarshalErr := json.Unmarshal(rec.Body.Bytes(), &listResp); unmarshalErr != nil {
		t.Fatalf("decode providers: %v", unmarshalErr)
	}
	if len(listResp.Items) != 1 || listResp.Items[0].ID != "github" {
		t.Fatalf("unexpected providers: %+v", listResp.Items)
	}

	// 2. Start redirects and sets state cookie
	startReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/github/start?redirect=/dashboard", nil)
	startRec := httptest.NewRecorder()
	r.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusFound {
		t.Fatalf("expected 302 on start, got %d", startRec.Code)
	}
	loc, err := url.Parse(startRec.Header().Get("Location"))
	if err != nil || loc.Query().Get("state") == "" {
		t.Fatalf("invalid redirect location: %q (%v)", startRec.Header().Get("Location"), err)
	}
	var stateCookie *http.Cookie
	for _, c := range startRec.Result().Cookies() {
		if c.Name == OAuthStateCookieName {
			stateCookie = c
		}
	}
	if stateCookie == nil || !stateCookie.HttpOnly {
		t.Fatalf("expected HttpOnly state cookie, got %+v", stateCookie)
	}

	// 3. Callback with mismatched state fails closed with redirect to /sign-in?oauth_error=AUTH_OAUTH_STATE_INVALID
	badReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/github/callback?code=c&state=tampered", nil)
	badReq.AddCookie(stateCookie)
	badRec := httptest.NewRecorder()
	r.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusFound || badRec.Header().Get("Location") != "/sign-in?oauth_error="+CodeOAuthStateInvalid {
		t.Fatalf("expected state error redirect, got %d %q", badRec.Code, badRec.Header().Get("Location"))
	}

	// 4. Valid callback succeeds, sets refresh cookie, redirects to /dashboard
	cbReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/github/callback?code=ok&state="+url.QueryEscape(loc.Query().Get("state")), nil)
	cbReq.AddCookie(stateCookie)
	cbReq.Header.Set("Sec-Fetch-Site", "cross-site")
	cbRec := httptest.NewRecorder()
	r.ServeHTTP(cbRec, cbReq)
	if cbRec.Code != http.StatusFound || cbRec.Header().Get("Location") != "/dashboard" {
		t.Fatalf("expected redirect to /dashboard, got %d %q", cbRec.Code, cbRec.Header().Get("Location"))
	}
	var refreshCookie *http.Cookie
	for _, c := range cbRec.Result().Cookies() {
		if c.Name == RefreshCookieName {
			refreshCookie = c
		}
	}
	if refreshCookie == nil || refreshCookie.Value == "" || !refreshCookie.HttpOnly {
		t.Fatalf("expected HttpOnly refresh cookie after oauth callback, got %+v", refreshCookie)
	}

	// 5. Upstream exchange error redirects with generic code without leaking error text
	stub.err = errors.New("secret-upstream-detail")
	errReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/github/callback?code=ok&state="+url.QueryEscape(loc.Query().Get("state")), nil)
	errReq.AddCookie(stateCookie)
	errRec := httptest.NewRecorder()
	r.ServeHTTP(errRec, errReq)
	if errRec.Code != http.StatusFound || errRec.Header().Get("Location") != "/sign-in?oauth_error="+CodeOAuthFailed {
		t.Fatalf("expected sanitized error redirect, got %d %q", errRec.Code, errRec.Header().Get("Location"))
	}

	// 6. Disabled OAuth during callback redirects to sign-in error instead of raw JSON 404.
	disabledMgr, err := NewOAuthManager(context.Background(), &config.OAuthConfig{Enabled: false}, builder, nil)
	if err != nil {
		t.Fatalf("NewOAuthManager disabled: %v", err)
	}
	disabledH := NewHandler(svc, res, authCfg, func(next http.Handler) http.Handler { return next }, nil).WithOAuthManager(disabledMgr)
	disabledRouter := chi.NewRouter()
	disabledRouter.Route("/api/v1", func(r chi.Router) { disabledH.RegisterRoutes(r) })
	disRec := httptest.NewRecorder()
	disabledRouter.ServeHTTP(disRec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/github/callback?code=ok&state=st", nil))
	if disRec.Code != http.StatusFound || disRec.Header().Get("Location") != "/sign-in?oauth_error="+CodeOAuthDisabled {
		t.Fatalf("expected disabled redirect, got %d %q", disRec.Code, disRec.Header().Get("Location"))
	}
}
