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

// Builder constructs a Provider instance from resolved configuration.
type Builder func(ctx context.Context, cfg *ProviderConfig) (Provider, error)

// NewProvider instantiates the built-in OAuth/OIDC provider matching cfg.Type.
func NewProvider(ctx context.Context, cfg *ProviderConfig) (Provider, error) {
	if cfg == nil {
		return nil, errors.New("oauth provider config is required")
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Type)) {
	case "":
		return nil, errors.New("oauth provider type is required")
	case "github":
		return NewGitHubProvider(ctx, cfg)
	case "oidc":
		return NewOIDCProvider(ctx, cfg)
	default:
		return nil, fmt.Errorf("unsupported oauth provider type %q", strings.ToLower(strings.TrimSpace(cfg.Type)))
	}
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
