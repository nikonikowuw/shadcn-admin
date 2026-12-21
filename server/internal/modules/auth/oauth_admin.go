package auth

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"tianshu/server/internal/modules/auth/internal/authdb"
	"tianshu/server/internal/modules/auth/oauthp"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
	"tianshu/server/internal/platform/security"
)

// OAuthProviderStore defines persistence required for admin-managed OAuth providers.
type OAuthProviderStore interface {
	ListOAuthProviders(ctx context.Context) ([]authdb.OauthProvider, error)
	GetOAuthProviderByKey(ctx context.Context, key string) (authdb.OauthProvider, error)
	UpsertOAuthProvider(ctx context.Context, arg *authdb.UpsertOAuthProviderParams) (authdb.OauthProvider, error)
	DeleteOAuthProvider(ctx context.Context, key string) (int64, error)
}

// OAuthSwitchReader reads the runtime global OAuth switch (feature.oauth_enabled).
type OAuthSwitchReader interface {
	OAuthEnabled(ctx context.Context) (enabled, found bool, err error)
}

// OAuthProviderAdminDTO is the admin view of an OAuth/OIDC provider.
// Plaintext client secrets are never returned.
type OAuthProviderAdminDTO struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`
	DisplayName string    `json:"display_name"`
	Enabled     bool      `json:"enabled"`
	ClientID    string    `json:"client_id"`
	HasSecret   bool      `json:"has_secret"`
	SecretHint  string    `json:"secret_hint"`
	IssuerURL   string    `json:"issuer_url"`
	RedirectURL string    `json:"redirect_url"`
	CallbackURL string    `json:"callback_url"`
	Scopes      []string  `json:"scopes"`
	SortOrder   int32     `json:"sort_order"`
	IsBuiltin   bool      `json:"is_builtin"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// OAuthProviderAdminListResponse wraps admin OAuth settings and provider entries.
type OAuthProviderAdminListResponse struct {
	OAuthEnabled         bool                    `json:"oauth_enabled"`
	CallbackBaseURL      string                  `json:"callback_base_url"`
	EncryptionConfigured bool                    `json:"encryption_configured"`
	Items                []OAuthProviderAdminDTO `json:"items"`
}

// UpsertOAuthProviderRequest validates admin create/update payloads for an OAuth provider.
type UpsertOAuthProviderRequest struct {
	Type         string   `json:"type" validate:"required,oneof=github oidc"`
	DisplayName  string   `json:"display_name" validate:"required,min=1,max=80"`
	Enabled      bool     `json:"enabled"`
	ClientID     string   `json:"client_id" validate:"max=512"`
	ClientSecret string   `json:"client_secret" validate:"max=2048"`
	ClearSecret  bool     `json:"clear_secret"`
	IssuerURL    string   `json:"issuer_url" validate:"max=1024"`
	RedirectURL  string   `json:"redirect_url" validate:"max=1024"`
	Scopes       []string `json:"scopes"`
	SortOrder    int32    `json:"sort_order"`
}

var oauthKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

func isBuiltinOAuthProvider(key string) bool {
	return key == "github" || key == "google"
}

func (m *OAuthManager) globalEnabled(ctx context.Context) (bool, error) {
	if m == nil {
		return false, nil
	}
	if m.switchReader == nil {
		return m.staticEnabled, nil
	}
	val, found, err := m.switchReader.OAuthEnabled(ctx)
	if err != nil {
		return false, err
	}
	if found {
		return val, nil
	}
	return m.staticEnabled, nil
}

func oauthRowFingerprint(row *authdb.OauthProvider, redirectURL, issuerURL string) string {
	raw, err := json.Marshal(struct {
		Type        string
		DisplayName string
		ClientID    string
		Ciphertext  string
		IssuerURL   string
		RedirectURL string
		Scopes      []string
	}{
		Type:        row.Type,
		DisplayName: row.DisplayName,
		ClientID:    strings.TrimSpace(row.ClientID),
		Ciphertext:  row.ClientSecretCiphertext,
		IssuerURL:   issuerURL,
		RedirectURL: redirectURL,
		Scopes:      row.Scopes,
	})
	if err != nil {
		return ""
	}
	return string(raw)
}

func isUnconfiguredSeedRow(row *authdb.OauthProvider) bool {
	return !row.Enabled && strings.TrimSpace(row.ClientID) == "" && row.ClientSecretCiphertext == ""
}

func (m *OAuthManager) loadSnapshot(ctx context.Context) (enabled bool, providers map[string]registeredOAuthProvider, ordered []OAuthProviderInfo, err error) {
	if m == nil {
		return false, nil, []OAuthProviderInfo{}, nil
	}
	if m.store == nil && m.switchReader == nil {
		return m.staticEnabled, m.staticProviders, m.staticOrdered, nil
	}

	// Read switchReader (which hits sysconfig's invalidated in-memory cache) before
	// serving the snapshot so toggling feature.oauth_enabled takes effect immediately.
	globalEnabled, switchErr := m.globalEnabled(ctx)
	if switchErr != nil {
		return false, nil, nil, switchErr
	}

	now := time.Now()
	m.mu.RLock()
	if m.cacheLoaded && now.Before(m.cacheExpiresAt) && m.cachedEnabled == globalEnabled {
		en, prov, ord := m.cachedEnabled, m.cachedProviders, m.cachedOrdered
		m.mu.RUnlock()
		return en, prov, ord, nil
	}
	gen := m.cacheGen
	prevProviders := m.cachedProviders
	m.mu.RUnlock()

	merged := make(map[string]registeredOAuthProvider, len(m.staticProviders))
	for k, v := range m.staticProviders {
		merged[k] = v
	}
	orderedList := make([]OAuthProviderInfo, 0, len(m.staticOrdered))
	seen := make(map[string]struct{}, len(m.staticOrdered))

	if globalEnabled && m.store != nil {
		rows, listErr := m.store.ListOAuthProviders(ctx)
		if listErr != nil {
			return false, nil, nil, listErr
		}
		for i := range rows {
			row := &rows[i]
			key := strings.ToLower(strings.TrimSpace(row.ProviderKey))
			// Leave YAML/env-configured providers intact when the DB only holds the empty seeded placeholder row.
			if isUnconfiguredSeedRow(row) {
				continue
			}
			if !row.Enabled {
				delete(merged, key)
				continue
			}
			redirectURL := strings.TrimSpace(row.RedirectUrl)
			if redirectURL == "" && m.callbackBaseURL != "" {
				redirectURL = m.callbackBaseURL + "/api/v1/auth/oauth/" + url.PathEscape(key) + "/callback"
			}
			issuerURL := strings.TrimSpace(row.IssuerUrl)
			if issuerURL == "" && key == "google" && row.Type == "oidc" {
				issuerURL = oauthp.GoogleIssuerURL
			}
			fp := oauthRowFingerprint(row, redirectURL, issuerURL)
			// Reuse existing adapter when config is unchanged so OIDC discovery and JWKS caches survive TTL refreshes.
			if prev, ok := prevProviders[key]; ok && fp != "" && prev.fingerprint == fp {
				merged[key] = prev
				orderedList = append(orderedList, prev.info)
				seen[key] = struct{}{}
				continue
			}
			secret, decErr := security.DecryptSecret(m.encKey, row.ClientSecretCiphertext)
			if decErr != nil {
				slog.Warn("skipping oauth provider: failed to decrypt client secret", "provider", key, "error", decErr)
				delete(merged, key)
				continue
			}
			if strings.TrimSpace(row.ClientID) == "" || strings.TrimSpace(secret) == "" {
				delete(merged, key)
				continue
			}
			adapter, buildErr := m.registry.Build(ctx, &oauthp.ProviderConfig{
				Name:         key,
				Type:         row.Type,
				DisplayName:  row.DisplayName,
				ClientID:     strings.TrimSpace(row.ClientID),
				ClientSecret: secret,
				IssuerURL:    issuerURL,
				RedirectURL:  redirectURL,
				Scopes:       row.Scopes,
				HTTPClient:   m.httpClient,
			})
			if buildErr != nil {
				slog.Warn("skipping oauth provider: failed to build adapter", "provider", key, "error", buildErr)
				delete(merged, key)
				continue
			}
			info := OAuthProviderInfo{
				ID:          key,
				Type:        adapter.Type(),
				DisplayName: row.DisplayName,
			}
			merged[key] = registeredOAuthProvider{info: info, provider: adapter, fingerprint: fp}
			orderedList = append(orderedList, info)
			seen[key] = struct{}{}
		}
	}

	if globalEnabled {
		for _, info := range m.staticOrdered {
			if _, exists := seen[info.ID]; exists {
				continue
			}
			if entry, stillPresent := merged[info.ID]; stillPresent {
				orderedList = append(orderedList, entry.info)
			}
		}
	} else {
		merged = map[string]registeredOAuthProvider{}
		orderedList = []OAuthProviderInfo{}
	}

	m.mu.Lock()
	if m.cacheGen == gen {
		m.cacheLoaded = true
		m.cacheExpiresAt = now.Add(oauthCacheTTL)
		m.cachedEnabled = globalEnabled
		m.cachedProviders = merged
		m.cachedOrdered = orderedList
	}
	m.mu.Unlock()

	return globalEnabled, merged, orderedList, nil
}

// EnabledContext reports whether OAuth login is currently active (respecting runtime switch).
func (m *OAuthManager) EnabledContext(ctx context.Context) (bool, error) {
	enabled, _, _, err := m.loadSnapshot(ctx)
	return enabled, err
}

// ProvidersContext returns currently active OAuth providers in display order.
func (m *OAuthManager) ProvidersContext(ctx context.Context) ([]OAuthProviderInfo, error) {
	enabled, _, ordered, err := m.loadSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	if !enabled || len(ordered) == 0 {
		return []OAuthProviderInfo{}, nil
	}
	out := make([]OAuthProviderInfo, len(ordered))
	copy(out, ordered)
	return out, nil
}

// LookupContext finds an active provider adapter by configured key.
func (m *OAuthManager) LookupContext(ctx context.Context, id string) (oauthp.Provider, bool, error) {
	enabled, providers, _, err := m.loadSnapshot(ctx)
	if err != nil {
		return nil, false, err
	}
	if !enabled {
		return nil, false, nil
	}
	entry, ok := providers[strings.ToLower(strings.TrimSpace(id))]
	if !ok {
		return nil, false, nil
	}
	return entry.provider, true, nil
}

func (m *OAuthManager) callbackURLFor(key, explicitRedirect string) string {
	if trimmed := strings.TrimSpace(explicitRedirect); trimmed != "" {
		return trimmed
	}
	path := "/api/v1/auth/oauth/" + url.PathEscape(key) + "/callback"
	if m != nil && m.callbackBaseURL != "" {
		return m.callbackBaseURL + path
	}
	return path
}

func (m *OAuthManager) toAdminDTO(row *authdb.OauthProvider) OAuthProviderAdminDTO {
	scopes := row.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	return OAuthProviderAdminDTO{
		ID:          row.ProviderKey,
		Type:        row.Type,
		DisplayName: row.DisplayName,
		Enabled:     row.Enabled,
		ClientID:    row.ClientID,
		HasSecret:   row.ClientSecretCiphertext != "",
		SecretHint:  row.SecretHint,
		IssuerURL:   row.IssuerUrl,
		RedirectURL: row.RedirectUrl,
		CallbackURL: m.callbackURLFor(row.ProviderKey, row.RedirectUrl),
		Scopes:      scopes,
		SortOrder:   row.SortOrder,
		IsBuiltin:   isBuiltinOAuthProvider(row.ProviderKey),
		UpdatedAt:   row.UpdatedAt.UTC(),
	}
}

func normalizeScopes(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		trimmed := strings.TrimSpace(s)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func validateOptionalURL(field, raw string, requireHTTPS bool) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: field, Tag: "url"}})
	}
	if requireHTTPS && u.Scheme != "https" {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: field, Tag: "url", Param: "https"}})
	}
	if requireHTTPS && validateOAuthURLHost(trimmed) != nil {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: field, Tag: "url"}})
	}
	return nil
}

// ListOAuthProvidersAdmin handles GET /api/v1/auth/oauth/admin/providers.
func (h *Handler) ListOAuthProvidersAdmin(w http.ResponseWriter, r *http.Request) error {
	if h.oauth == nil || h.oauth.store == nil {
		return errOAuthDisabled()
	}
	rows, err := h.oauth.store.ListOAuthProviders(r.Context())
	if err != nil {
		return err
	}
	enabled, err := h.oauth.globalEnabled(r.Context())
	if err != nil {
		return err
	}
	items := make([]OAuthProviderAdminDTO, 0, len(rows))
	for i := range rows {
		items = append(items, h.oauth.toAdminDTO(&rows[i]))
	}
	httpx.OK(w, OAuthProviderAdminListResponse{
		OAuthEnabled:         enabled,
		CallbackBaseURL:      h.oauth.callbackBaseURL,
		EncryptionConfigured: len(h.oauth.encKey) == 32 && !h.oauth.requireExplicitKey,
		Items:                items,
	})
	return nil
}

// UpsertOAuthProviderAdmin handles PUT /api/v1/auth/oauth/admin/providers/{provider}.
func (h *Handler) UpsertOAuthProviderAdmin(w http.ResponseWriter, r *http.Request) error {
	if h.oauth == nil || h.oauth.store == nil {
		return errOAuthDisabled()
	}
	key := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "provider")))
	if !oauthKeyPattern.MatchString(key) {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "provider", Tag: "pattern"}})
	}
	req, err := httpx.BindJSON[UpsertOAuthProviderRequest](w, r)
	if err != nil {
		return err
	}
	if key == "github" && req.Type != "github" {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "type", Tag: "eq", Param: "github"}})
	}
	if key == "google" && req.Type != "oidc" {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "type", Tag: "eq", Param: "oidc"}})
	}

	issuerURL := strings.TrimSpace(req.IssuerURL)
	if req.Type == "oidc" && issuerURL == "" && key == "google" {
		issuerURL = oauthp.GoogleIssuerURL
	}
	if req.Type == "oidc" && issuerURL == "" {
		return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "issuer_url", Tag: "required"}})
	}
	if urlErr := validateOptionalURL("issuer_url", issuerURL, h.oauth.isProd); urlErr != nil {
		return urlErr
	}
	redirectURL := strings.TrimSpace(req.RedirectURL)
	if urlErr := validateOptionalURL("redirect_url", redirectURL, h.oauth.isProd); urlErr != nil {
		return urlErr
	}

	existingCiphertext := ""
	existingHint := ""
	existing, getErr := h.oauth.store.GetOAuthProviderByKey(r.Context(), key)
	if getErr == nil {
		existingCiphertext = existing.ClientSecretCiphertext
		existingHint = existing.SecretHint
	} else if appErr, ok := apperr.As(getErr); !ok || appErr.Code != apperr.CodeNotFound {
		return getErr
	}

	ciphertext := existingCiphertext
	hint := existingHint
	newSecret := strings.TrimSpace(req.ClientSecret)
	switch {
	case newSecret != "":
		if h.oauth.requireExplicitKey || len(h.oauth.encKey) != 32 {
			return errOAuthEncryptionKeyMissing()
		}
		enc, encErr := security.EncryptSecret(h.oauth.encKey, newSecret)
		if encErr != nil {
			return apperr.Internal(encErr)
		}
		ciphertext = enc
		hint = security.SecretHint(newSecret)
	case req.ClearSecret:
		ciphertext = ""
		hint = ""
	}

	clientID := strings.TrimSpace(req.ClientID)
	if req.Enabled {
		if clientID == "" {
			return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "client_id", Tag: "required"}})
		}
		if ciphertext == "" {
			return errOAuthSecretRequired()
		}
		if redirectURL == "" && h.oauth.callbackBaseURL == "" {
			return apperr.ValidationFailed([]apperr.FieldDetail{{Field: "redirect_url", Tag: "required"}})
		}
	}

	scopes := normalizeScopes(req.Scopes)
	if len(scopes) == 0 {
		if req.Type == "github" {
			scopes = []string{"read:user", "user:email"}
		} else {
			scopes = []string{"openid", "email", "profile"}
		}
	}

	saved, err := h.oauth.store.UpsertOAuthProvider(r.Context(), &authdb.UpsertOAuthProviderParams{
		ProviderKey:            key,
		Type:                   req.Type,
		DisplayName:            strings.TrimSpace(req.DisplayName),
		Enabled:                req.Enabled,
		ClientID:               clientID,
		ClientSecretCiphertext: ciphertext,
		SecretHint:             hint,
		IssuerUrl:              issuerURL,
		RedirectUrl:            redirectURL,
		Scopes:                 scopes,
		SortOrder:              req.SortOrder,
	})
	if err != nil {
		return err
	}
	h.oauth.Invalidate()
	httpx.OK(w, h.oauth.toAdminDTO(&saved))
	return nil
}

// DeleteOAuthProviderAdmin handles DELETE /api/v1/auth/oauth/admin/providers/{provider}.
func (h *Handler) DeleteOAuthProviderAdmin(w http.ResponseWriter, r *http.Request) error {
	if h.oauth == nil || h.oauth.store == nil {
		return errOAuthDisabled()
	}
	key := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "provider")))
	if isBuiltinOAuthProvider(key) {
		return errOAuthBuiltinDelete()
	}
	n, err := h.oauth.store.DeleteOAuthProvider(r.Context(), key)
	if err != nil {
		return err
	}
	if n == 0 {
		return errOAuthProviderNotFound()
	}
	h.oauth.Invalidate()
	httpx.NoContent(w)
	return nil
}
