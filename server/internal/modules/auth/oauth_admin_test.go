package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"tianshu/server/internal/modules/auth/internal/authdb"
	"tianshu/server/internal/modules/auth/oauthp"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/i18n"
	"tianshu/server/internal/platform/security"
)

type memOAuthProviderStore struct {
	rows      map[string]authdb.OauthProvider
	listCalls int
	onList    func()
}

func newMemOAuthProviderStore() *memOAuthProviderStore {
	return &memOAuthProviderStore{rows: make(map[string]authdb.OauthProvider)}
}

func (m *memOAuthProviderStore) ListOAuthProviders(_ context.Context) ([]authdb.OauthProvider, error) {
	m.listCalls++
	if m.onList != nil {
		m.onList()
	}
	out := make([]authdb.OauthProvider, 0, len(m.rows))
	for _, r := range m.rows {
		out = append(out, r)
	}
	return out, nil
}

func (m *memOAuthProviderStore) GetOAuthProviderByKey(_ context.Context, key string) (authdb.OauthProvider, error) {
	r, ok := m.rows[key]
	if !ok {
		return authdb.OauthProvider{}, apperr.NotFound(apperr.CodeNotFound, "not found")
	}
	return r, nil
}

func (m *memOAuthProviderStore) UpsertOAuthProvider(_ context.Context, arg *authdb.UpsertOAuthProviderParams) (authdb.OauthProvider, error) {
	row := authdb.OauthProvider{
		ProviderKey:            arg.ProviderKey,
		Type:                   arg.Type,
		DisplayName:            arg.DisplayName,
		Enabled:                arg.Enabled,
		ClientID:               arg.ClientID,
		ClientSecretCiphertext: arg.ClientSecretCiphertext,
		SecretHint:             arg.SecretHint,
		IssuerUrl:              arg.IssuerUrl,
		RedirectUrl:            arg.RedirectUrl,
		Scopes:                 arg.Scopes,
		SortOrder:              arg.SortOrder,
		UpdatedAt:              time.Now().UTC(),
	}
	m.rows[arg.ProviderKey] = row
	return row, nil
}

func (m *memOAuthProviderStore) DeleteOAuthProvider(_ context.Context, key string) (int64, error) {
	if _, ok := m.rows[key]; !ok {
		return 0, nil
	}
	delete(m.rows, key)
	return 1, nil
}

type stubSwitchReader struct {
	enabled bool
	found   bool
}

func (s *stubSwitchReader) OAuthEnabled(_ context.Context) (enabled, found bool, err error) {
	return s.enabled, s.found, nil
}

func TestOAuthAdminCRUDAndDynamicSwitch(t *testing.T) {
	store := newMemOAuthProviderStore()
	sw := &stubSwitchReader{enabled: false, found: true}

	reg := oauthp.NewRegistry()
	reg.Register("github", func(_ context.Context, _ *oauthp.ProviderConfig) (oauthp.Provider, error) {
		return &stubOAuthProvider{typ: "github", authURL: "https://github.example/auth"}, nil
	})
	reg.Register("oidc", func(_ context.Context, _ *oauthp.ProviderConfig) (oauthp.Provider, error) {
		return &stubOAuthProvider{typ: "oidc", authURL: "https://sso.example/auth"}, nil
	})

	mgr, err := NewOAuthManager(context.Background(), &config.OAuthConfig{
		CallbackBaseURL: "http://localhost:5173",
	}, reg, nil)
	if err != nil {
		t.Fatalf("NewOAuthManager: %v", err)
	}
	mgr.WithDynamicStore(store, sw, "0123456789abcdef0123456789abcdef", "", true)

	platformBundles, _ := i18n.DefaultBundles()
	moduleBundles, _ := LocaleBundles()
	cat, _ := i18n.NewCatalog(append(platformBundles, moduleBundles...)...)
	res := httpx.NewResponder(nil, cat)

	svc, _ := newUnitAuthService(t, &stubAuthStore{})
	h := NewHandler(svc, res, config.AuthConfig{
		JWTSecret: "0123456789abcdef0123456789abcdef",
	}, func(next http.Handler) http.Handler { return next }, nil).
		WithOAuthManager(mgr).
		WithPermissionMiddleware(func(_ string) func(http.Handler) http.Handler {
			return func(next http.Handler) http.Handler { return next }
		})

	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) { h.RegisterRoutes(r) })

	// 1. Create/update GitHub with secret -> encrypted in store, masked in response.
	body, _ := json.Marshal(UpsertOAuthProviderRequest{
		Type:         "github",
		DisplayName:  "GitHub",
		Enabled:      true,
		ClientID:     "gh-client-id",
		ClientSecret: "gh-secret-value-9988",
		SortOrder:    10,
	})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/auth/oauth/admin/providers/github", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on upsert github, got %d: %s", rec.Code, rec.Body.String())
	}
	if bytes.Contains(rec.Body.Bytes(), []byte("gh-secret-value-9988")) {
		t.Fatalf("response must never leak plaintext client_secret: %s", rec.Body.String())
	}
	if store.rows["github"].ClientSecretCiphertext == "gh-secret-value-9988" || store.rows["github"].SecretHint != "••••9988" {
		t.Fatalf("expected encrypted secret and masked hint, got %+v", store.rows["github"])
	}

	// 2. Global switch off -> public /oauth/providers returns empty list.
	pubRec := httptest.NewRecorder()
	r.ServeHTTP(pubRec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/providers", nil))
	var pubResp OAuthProvidersResponse
	_ = json.Unmarshal(pubRec.Body.Bytes(), &pubResp)
	if len(pubResp.Items) != 0 {
		t.Fatalf("expected empty providers when feature.oauth_enabled=false, got %+v", pubResp.Items)
	}

	// 3. Global switch on WITHOUT manual Invalidate -> GitHub becomes active immediately.
	sw.enabled = true
	pubRec = httptest.NewRecorder()
	r.ServeHTTP(pubRec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/providers", nil))
	_ = json.Unmarshal(pubRec.Body.Bytes(), &pubResp)
	if len(pubResp.Items) != 1 || pubResp.Items[0].ID != "github" {
		t.Fatalf("expected github to be active immediately after enabling switch, got %+v", pubResp.Items)
	}

	// 3b. Admin list endpoint reads ListOAuthProviders only once.
	beforeList := store.listCalls
	listRec := httptest.NewRecorder()
	r.ServeHTTP(listRec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/admin/providers", nil))
	if listRec.Code != http.StatusOK || store.listCalls-beforeList != 1 {
		t.Fatalf("expected 200 and exactly 1 ListOAuthProviders call, got %d and %d calls", listRec.Code, store.listCalls-beforeList)
	}

	// 4. Updating without client_secret keeps existing ciphertext.
	updateBody, _ := json.Marshal(UpsertOAuthProviderRequest{
		Type:        "github",
		DisplayName: "GitHub Enterprise",
		Enabled:     true,
		ClientID:    "gh-client-id-2",
		SortOrder:   10,
	})
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/auth/oauth/admin/providers/github", bytes.NewReader(updateBody)))
	if rec.Code != http.StatusOK || store.rows["github"].ClientSecretCiphertext == "" {
		t.Fatalf("expected update without secret to preserve ciphertext, got %d %+v", rec.Code, store.rows["github"])
	}

	// 5. Built-in provider cannot be deleted.
	delRec := httptest.NewRecorder()
	r.ServeHTTP(delRec, httptest.NewRequest(http.MethodDelete, "/api/v1/auth/oauth/admin/providers/github", nil))
	if delRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 deleting built-in github, got %d", delRec.Code)
	}

	// 6. Custom OIDC provider can be added and deleted.
	oidcBody, _ := json.Marshal(UpsertOAuthProviderRequest{
		Type:         "oidc",
		DisplayName:  "Corp SSO",
		Enabled:      true,
		ClientID:     "corp-id",
		ClientSecret: "corp-secret-1234",
		IssuerURL:    "https://sso.example.com",
		SortOrder:    30,
	})
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/auth/oauth/admin/providers/corp_sso", bytes.NewReader(oidcBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 creating custom oidc, got %d: %s", rec.Code, rec.Body.String())
	}
	delRec = httptest.NewRecorder()
	r.ServeHTTP(delRec, httptest.NewRequest(http.MethodDelete, "/api/v1/auth/oauth/admin/providers/corp_sso", nil))
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 deleting custom oidc, got %d", delRec.Code)
	}
}

func TestOAuthAdminProductionRequiresExplicitEncryptionKey(t *testing.T) {
	store := newMemOAuthProviderStore()
	mgr, _ := NewOAuthManager(context.Background(), &config.OAuthConfig{}, nil, nil)
	mgr.WithDynamicStore(store, nil, "", "dev-jwt-secret-0123456789abcdef01", true)

	platformBundles, _ := i18n.DefaultBundles()
	moduleBundles, _ := LocaleBundles()
	cat, _ := i18n.NewCatalog(append(platformBundles, moduleBundles...)...)
	res := httpx.NewResponder(nil, cat)
	svc, _ := newUnitAuthService(t, &stubAuthStore{})
	h := NewHandler(svc, res, config.AuthConfig{}, func(next http.Handler) http.Handler { return next }, nil).
		WithOAuthManager(mgr).
		WithPermissionMiddleware(func(_ string) func(http.Handler) http.Handler {
			return func(next http.Handler) http.Handler { return next }
		})

	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) { h.RegisterRoutes(r) })

	body, _ := json.Marshal(UpsertOAuthProviderRequest{
		Type:         "github",
		DisplayName:  "GitHub",
		Enabled:      true,
		ClientID:     "cid",
		ClientSecret: "secret-1234",
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/auth/oauth/admin/providers/github", bytes.NewReader(body)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when encryption_key missing in production, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestOAuthAdminProductionURLAndRedirectValidation(t *testing.T) {
	store := newMemOAuthProviderStore()
	mgr, _ := NewOAuthManager(context.Background(), &config.OAuthConfig{}, oauthp.NewRegistry(), nil)
	mgr.WithDynamicStore(store, nil, "0123456789abcdef0123456789abcdef", "", true)

	platformBundles, _ := i18n.DefaultBundles()
	moduleBundles, _ := LocaleBundles()
	cat, _ := i18n.NewCatalog(append(platformBundles, moduleBundles...)...)
	res := httpx.NewResponder(nil, cat)
	svc, _ := newUnitAuthService(t, &stubAuthStore{})
	h := NewHandler(svc, res, config.AuthConfig{}, func(next http.Handler) http.Handler { return next }, nil).
		WithOAuthManager(mgr).
		WithPermissionMiddleware(func(_ string) func(http.Handler) http.Handler {
			return func(next http.Handler) http.Handler { return next }
		})

	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) { h.RegisterRoutes(r) })

	// Plain http:// issuer_url must be rejected in production.
	httpIssuer, _ := json.Marshal(UpsertOAuthProviderRequest{
		Type:         "oidc",
		DisplayName:  "Corp SSO",
		Enabled:      true,
		ClientID:     "cid",
		ClientSecret: "secret-1234",
		IssuerURL:    "http://sso.example.com",
		RedirectURL:  "https://app.example.com/api/v1/auth/oauth/corp_sso/callback",
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/auth/oauth/admin/providers/corp_sso", bytes.NewReader(httpIssuer)))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for http issuer_url in production, got %d: %s", rec.Code, rec.Body.String())
	}

	// Plain http:// redirect_url must be rejected in production.
	httpRedirect, _ := json.Marshal(UpsertOAuthProviderRequest{
		Type:         "github",
		DisplayName:  "GitHub",
		Enabled:      true,
		ClientID:     "cid",
		ClientSecret: "secret-1234",
		RedirectURL:  "http://app.example.com/api/v1/auth/oauth/github/callback",
	})
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/auth/oauth/admin/providers/github", bytes.NewReader(httpRedirect)))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for http redirect_url in production, got %d: %s", rec.Code, rec.Body.String())
	}

	// Enabling a provider with empty redirect_url and empty callback_base_url must be rejected.
	missingRedirect, _ := json.Marshal(UpsertOAuthProviderRequest{
		Type:         "github",
		DisplayName:  "GitHub",
		Enabled:      true,
		ClientID:     "cid",
		ClientSecret: "secret-1234",
	})
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/auth/oauth/admin/providers/github", bytes.NewReader(missingRedirect)))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 when redirect_url and callback_base_url are both empty, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestOAuthManagerSeedRowReuseAndInvalidationRace(t *testing.T) {
	buildCount := 0
	reg := oauthp.NewRegistry()
	reg.Register("github", func(_ context.Context, _ *oauthp.ProviderConfig) (oauthp.Provider, error) {
		buildCount++
		return &stubOAuthProvider{typ: "github", authURL: "https://github.example/auth"}, nil
	})

	store := newMemOAuthProviderStore()
	// Empty seeded placeholder row must NOT wipe out YAML-configured GitHub provider.
	store.rows["github"] = authdb.OauthProvider{
		ProviderKey: "github",
		Type:        "github",
		DisplayName: "GitHub",
		Enabled:     false,
	}

	sw := &stubSwitchReader{enabled: true, found: true}
	mgr, err := NewOAuthManager(context.Background(), &config.OAuthConfig{
		Enabled:         true,
		CallbackBaseURL: "https://app.example.com",
		Providers: map[string]config.OAuthProviderConfig{
			"github": {Enabled: true, Type: "github", DisplayName: "GitHub", ClientID: "yaml-id", ClientSecret: "yaml-secret"},
		},
	}, reg, nil)
	if err != nil {
		t.Fatalf("NewOAuthManager: %v", err)
	}
	mgr.WithDynamicStore(store, sw, "0123456789abcdef0123456789abcdef", "", true)

	items, err := mgr.ProvidersContext(context.Background())
	if err != nil || len(items) != 1 || items[0].ID != "github" {
		t.Fatalf("expected empty seeded row to keep YAML github provider, got %+v (%v)", items, err)
	}

	// Configured DB row with enabled=false MUST disable the YAML provider.
	store.rows["github"] = authdb.OauthProvider{
		ProviderKey: "github",
		Type:        "github",
		DisplayName: "GitHub",
		Enabled:     false,
		ClientID:    "db-id",
	}
	mgr.Invalidate()
	items, err = mgr.ProvidersContext(context.Background())
	if err != nil || len(items) != 0 {
		t.Fatalf("expected configured disabled DB row to override YAML provider, got %+v (%v)", items, err)
	}

	// Reusing adapter when row is unchanged across TTL expiry avoids rebuilding.
	encSecret, err := security.EncryptSecret(mgr.encKey, "db-secret-1234")
	if err != nil {
		t.Fatalf("EncryptSecret: %v", err)
	}
	store.rows["github"] = authdb.OauthProvider{
		ProviderKey:            "github",
		Type:                   "github",
		DisplayName:            "GitHub",
		Enabled:                true,
		ClientID:               "db-id",
		ClientSecretCiphertext: encSecret,
	}
	buildCount = 0
	mgr.Invalidate()
	if _, err = mgr.ProvidersContext(context.Background()); err != nil || buildCount != 1 {
		t.Fatalf("expected initial buildCount=1, got %d (%v)", buildCount, err)
	}
	// Expire TTL without calling Invalidate() -> adapter should be reused.
	mgr.mu.Lock()
	mgr.cacheExpiresAt = time.Now().Add(-time.Second)
	mgr.mu.Unlock()
	if _, err = mgr.ProvidersContext(context.Background()); err != nil || buildCount != 1 {
		t.Fatalf("expected unchanged provider to reuse adapter across TTL expiry, got buildCount=%d (%v)", buildCount, err)
	}

	// Invalidate racing with an in-flight loadSnapshot must not cache stale snapshot.
	mgr.Invalidate()
	store.onList = func() {
		store.onList = nil
		mgr.Invalidate()
	}
	if _, err = mgr.ProvidersContext(context.Background()); err != nil {
		t.Fatalf("ProvidersContext during race: %v", err)
	}
	mgr.mu.RLock()
	loaded := mgr.cacheLoaded
	mgr.mu.RUnlock()
	if loaded {
		t.Fatal("expected concurrent Invalidate to prevent stale snapshot from populating cache")
	}
}
