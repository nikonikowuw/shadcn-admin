package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"tianshu/server/internal/modules/auth/oauthp"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/security"
)

const (
	// OAuthStateCookieName is the short-lived HttpOnly cookie binding OAuth start and callback.
	OAuthStateCookieName = "tianshu_oauth_state"
	oauthStateCookiePath = "/api/v1/auth/oauth"
	oauthStateTTL        = 10 * time.Minute
	oauthStateDomainTag  = "tianshu-oauth-state-v1"
	oauthSecretDomainTag = "tianshu-oauth-secret-v1" //nolint:gosec // G101: domain separation label, not a credential.
	oauthCacheTTL        = 10 * time.Second
)

// OAuthProviderInfo describes an enabled OAuth/OIDC provider exposed to the login page.
type OAuthProviderInfo struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	DisplayName string `json:"display_name"`
}

// OAuthProvidersResponse wraps the enabled provider list in a named JSON object.
type OAuthProvidersResponse struct {
	Items []OAuthProviderInfo `json:"items"`
}

type registeredOAuthProvider struct {
	info        OAuthProviderInfo
	provider    oauthp.Provider
	fingerprint string
}

// OAuthManager holds static YAML/env and dynamic database-backed OAuth/OIDC providers
// behind a short-TTL cache with immediate invalidation on admin mutations.
type OAuthManager struct {
	staticEnabled        bool
	callbackBaseURL      string
	frontendRedirectBase string
	buildProvider        oauthp.Builder
	httpClient           *http.Client
	store                OAuthProviderStore
	switchReader         OAuthSwitchReader
	encKey               []byte
	isProd               bool
	requireExplicitKey   bool

	staticProviders map[string]registeredOAuthProvider
	staticOrdered   []OAuthProviderInfo

	mu              sync.RWMutex
	cacheLoaded     bool
	cacheGen        uint64
	cacheExpiresAt  time.Time
	cachedEnabled   bool
	cachedProviders map[string]registeredOAuthProvider
	cachedOrdered   []OAuthProviderInfo
}

// NewOAuthManager builds enabled providers from cfg using buildProvider (defaults to oauthp.NewProvider).
func NewOAuthManager(ctx context.Context, cfg *config.OAuthConfig, buildProvider oauthp.Builder, httpClient *http.Client) (*OAuthManager, error) {
	if buildProvider == nil {
		buildProvider = oauthp.NewProvider
	}
	mgr := &OAuthManager{
		staticEnabled:        cfg != nil && cfg.Enabled,
		frontendRedirectBase: "/",
		buildProvider:        buildProvider,
		httpClient:           httpClient,
		staticProviders:      make(map[string]registeredOAuthProvider),
		staticOrdered:        []OAuthProviderInfo{},
	}
	if cfg == nil {
		return mgr, nil
	}
	mgr.callbackBaseURL = strings.TrimRight(strings.TrimSpace(cfg.CallbackBaseURL), "/")
	if base := strings.TrimSpace(cfg.FrontendRedirectBase); base != "" {
		mgr.frontendRedirectBase = strings.TrimRight(base, "/")
		if mgr.frontendRedirectBase == "" {
			mgr.frontendRedirectBase = "/"
		}
	}
	if !cfg.Enabled {
		return mgr, nil
	}

	keys := make([]string, 0, len(cfg.Providers))
	for k := range cfg.Providers {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, rawKey := range keys {
		pCfg := cfg.Providers[rawKey]
		if !pCfg.Enabled {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(rawKey))
		effType := resolveOAuthProviderType(key, pCfg.Type)
		redirectURL := strings.TrimSpace(pCfg.RedirectURL)
		if redirectURL == "" && mgr.callbackBaseURL != "" {
			redirectURL = mgr.callbackBaseURL + "/api/v1/auth/oauth/" + url.PathEscape(key) + "/callback"
		}
		displayName := strings.TrimSpace(pCfg.DisplayName)
		if displayName == "" {
			displayName = defaultDisplayName(key)
		}
		issuerURL := strings.TrimSpace(pCfg.IssuerURL)
		if issuerURL == "" && key == "google" && effType == "oidc" {
			issuerURL = oauthp.GoogleIssuerURL
		}

		adapter, err := buildProvider(ctx, &oauthp.ProviderConfig{
			Name:         key,
			Type:         effType,
			DisplayName:  displayName,
			ClientID:     strings.TrimSpace(pCfg.ClientID),
			ClientSecret: strings.TrimSpace(pCfg.ClientSecret),
			IssuerURL:    issuerURL,
			RedirectURL:  redirectURL,
			Scopes:       pCfg.Scopes,
			HTTPClient:   httpClient,
		})
		if err != nil {
			return nil, fmt.Errorf("init oauth provider %q: %w", key, err)
		}

		info := OAuthProviderInfo{
			ID:          key,
			Type:        adapter.Type(),
			DisplayName: displayName,
		}
		mgr.staticProviders[key] = registeredOAuthProvider{
			info:     info,
			provider: adapter,
		}
		mgr.staticOrdered = append(mgr.staticOrdered, info)
	}

	return mgr, nil
}

// WithDynamicStore enables runtime database-backed OAuth provider management.
// When explicitEncryptionKey is non-empty, it is used directly; otherwise in
// non-production environments devFallbackSecret derives a domain-separated key.
func (m *OAuthManager) WithDynamicStore(
	store OAuthProviderStore,
	switchReader OAuthSwitchReader,
	explicitEncryptionKey, devFallbackSecret string,
	isProd bool,
) *OAuthManager {
	m.store = store
	m.switchReader = switchReader
	m.isProd = isProd
	m.requireExplicitKey = isProd && strings.TrimSpace(explicitEncryptionKey) == ""
	if isProd && m.httpClient == nil {
		m.httpClient = newSSRFSafeHTTPClient()
	}
	switch {
	case strings.TrimSpace(explicitEncryptionKey) != "":
		m.encKey = security.DeriveEncryptionKey(strings.TrimSpace(explicitEncryptionKey), oauthSecretDomainTag)
	case !isProd && strings.TrimSpace(devFallbackSecret) != "":
		m.encKey = security.DeriveEncryptionKey(strings.TrimSpace(devFallbackSecret), oauthSecretDomainTag)
	default:
		m.encKey = nil
	}
	m.Invalidate()
	return m
}

// Invalidate drops the cached OAuth switch and provider snapshot immediately.
func (m *OAuthManager) Invalidate() {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.cacheLoaded = false
	m.cacheGen++
	m.cacheExpiresAt = time.Time{}
	m.cachedEnabled = false
	m.cachedProviders = nil
	m.cachedOrdered = nil
	m.mu.Unlock()
}

// FrontendURL builds a redirect target under frontend_redirect_base for an in-app relative path.
func (m *OAuthManager) FrontendURL(relPath string) string {
	safe := sanitizeOAuthRedirectPath(relPath)
	base := "/"
	if m != nil && m.frontendRedirectBase != "" {
		base = m.frontendRedirectBase
	}
	if base == "/" {
		return safe
	}
	if strings.HasPrefix(base, "http://") || strings.HasPrefix(base, "https://") {
		return strings.TrimRight(base, "/") + safe
	}
	if safe == "/" {
		return base
	}
	return strings.TrimRight(base, "/") + safe
}

// SignInErrorURL returns the frontend sign-in URL carrying a semantic oauth_error code.
func (m *OAuthManager) SignInErrorURL(code string) string {
	return m.FrontendURL("/sign-in?oauth_error=" + url.QueryEscape(code))
}

func resolveOAuthProviderType(key, rawType string) string {
	if t := strings.ToLower(strings.TrimSpace(rawType)); t != "" {
		return t
	}
	switch key {
	case "github":
		return "github"
	case "google":
		return "oidc"
	default:
		return ""
	}
}

func defaultDisplayName(key string) string {
	switch key {
	case "github":
		return "GitHub"
	case "google":
		return "Google"
	default:
		return key
	}
}

type oauthStatePayload struct {
	State        string `json:"s"`
	Provider     string `json:"p"`
	CodeVerifier string `json:"v"`
	Nonce        string `json:"n"`
	Redirect     string `json:"r"`
	ExpiresAt    int64  `json:"e"`
}

func deriveOAuthStateKey(jwtSecret string) []byte {
	mac := hmac.New(sha256.New, []byte(jwtSecret))
	_, _ = mac.Write([]byte(oauthStateDomainTag))
	return mac.Sum(nil)
}

func sealOAuthState(payload *oauthStatePayload, secret string) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, deriveOAuthStateKey(secret))
	_, _ = mac.Write([]byte(encoded))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return encoded + "." + sig, nil
}

func openOAuthState(cookieValue, secret string, now time.Time) (oauthStatePayload, error) {
	encoded, sig, ok := strings.Cut(cookieValue, ".")
	if !ok || encoded == "" || sig == "" {
		return oauthStatePayload{}, errors.New("malformed oauth state cookie")
	}
	mac := hmac.New(sha256.New, deriveOAuthStateKey(secret))
	_, _ = mac.Write([]byte(encoded))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(sig), []byte(expected)) {
		return oauthStatePayload{}, errors.New("invalid oauth state cookie signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return oauthStatePayload{}, err
	}
	var payload oauthStatePayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return oauthStatePayload{}, err
	}
	if payload.ExpiresAt <= now.Unix() {
		return oauthStatePayload{}, errors.New("oauth state cookie expired")
	}
	if payload.State == "" || payload.Provider == "" {
		return oauthStatePayload{}, errors.New("oauth state cookie missing fields")
	}
	return payload, nil
}

func randomBase64URL(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// sanitizeOAuthRedirectPath allows only single-slash in-app relative paths to prevent open redirects.
func sanitizeOAuthRedirectPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "//") {
		return "/"
	}
	if strings.ContainsAny(trimmed, "\\\r\n") {
		return "/"
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return "/"
	}
	return trimmed
}
