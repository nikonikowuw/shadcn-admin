// Package oauthp defines pluggable OAuth 2.0 and OIDC provider adapters
// isolated from HTTP routing and database persistence.
package oauthp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// Identity is the normalized user profile returned by an OAuth/OIDC provider.
type Identity struct {
	Provider      string
	Subject       string
	Email         string
	EmailVerified bool
	DisplayName   string
}

// AuthOptions carries per-request anti-CSRF, PKCE, and OIDC replay-protection values.
type AuthOptions struct {
	State        string
	CodeVerifier string
	Nonce        string
}

// Provider encapsulates protocol-specific authorization URL construction and code exchange.
type Provider interface {
	Type() string
	AuthURL(ctx context.Context, opts AuthOptions) (string, error)
	Exchange(ctx context.Context, code, codeVerifier, expectedNonce string) (Identity, error)
}

// ProviderConfig contains resolved settings passed to a provider Factory.
type ProviderConfig struct {
	Name         string
	Type         string
	DisplayName  string
	ClientID     string
	ClientSecret string
	IssuerURL    string
	RedirectURL  string
	Scopes       []string
	HTTPClient   *http.Client
}

// Factory constructs a Provider instance from resolved configuration.
type Factory func(ctx context.Context, cfg *ProviderConfig) (Provider, error)

// Registry maps adapter type names (for example "github" or "oidc") to factories.
type Registry struct {
	factories map[string]Factory
}

// NewRegistry returns an empty provider registry.
func NewRegistry() *Registry {
	return &Registry{
		factories: make(map[string]Factory),
	}
}

// DefaultRegistry returns a registry pre-populated with the built-in "github" and "oidc" adapters.
func DefaultRegistry() *Registry {
	r := NewRegistry()
	r.Register("github", NewGitHubProvider)
	r.Register("oidc", NewOIDCProvider)
	return r
}

// Register binds a factory function to typeName (case-insensitive).
func (r *Registry) Register(typeName string, factory Factory) {
	key := strings.ToLower(strings.TrimSpace(typeName))
	if key == "" || factory == nil {
		return
	}
	r.factories[key] = factory
}

// Build instantiates the provider matching cfg.Type.
func (r *Registry) Build(ctx context.Context, cfg *ProviderConfig) (Provider, error) {
	if cfg == nil {
		return nil, errors.New("oauth provider config is required")
	}
	key := strings.ToLower(strings.TrimSpace(cfg.Type))
	if key == "" {
		return nil, errors.New("oauth provider type is required")
	}
	factory, ok := r.factories[key]
	if !ok {
		return nil, fmt.Errorf("unsupported oauth provider type %q", key)
	}
	return factory(ctx, cfg)
}

// SanitizeEmail normalizes email addresses to lowercase trimmed form.
func SanitizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func displayNameFallback(displayName, secondary, email string) string {
	if s := strings.TrimSpace(displayName); s != "" {
		return truncateRunes(s, 80)
	}
	if s := strings.TrimSpace(secondary); s != "" {
		return truncateRunes(s, 80)
	}
	if local, _, ok := strings.Cut(email, "@"); ok && strings.TrimSpace(local) != "" {
		return truncateRunes(strings.TrimSpace(local), 80)
	}
	return "User"
}

func truncateRunes(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen])
}
