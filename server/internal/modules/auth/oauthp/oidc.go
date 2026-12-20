package oauthp

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const (
	// GoogleIssuerURL is the standard OpenID Connect issuer URL for Google Sign-In.
	GoogleIssuerURL = "https://accounts.google.com"

	oidcDiscoveryTimeout = 10 * time.Second
)

// OIDCProvider implements standard OpenID Connect Authorization Code + PKCE + ID Token verification.
// Google Sign-In and any compliant IdP (Keycloak, Authentik, Casdoor, Logto, Okta, etc.) share this adapter.
type OIDCProvider struct {
	name         string
	issuerURL    string
	clientID     string
	clientSecret string
	redirectURL  string
	scopes       []string
	httpClient   *http.Client

	mu       sync.Mutex
	oauthCfg *oauth2.Config
	verifier *oidc.IDTokenVerifier
}

// NewOIDCProvider constructs a lazy-discovering OIDC provider so startup does not fail
// when an external IdP experiences transient downtime.
func NewOIDCProvider(_ context.Context, cfg *ProviderConfig) (Provider, error) {
	if cfg == nil {
		return nil, errors.New("oidc provider config is required")
	}
	name := strings.ToLower(strings.TrimSpace(cfg.Name))
	if name == "" {
		return nil, errors.New("oidc provider name is required")
	}
	issuer := strings.TrimSpace(cfg.IssuerURL)
	if issuer == "" && name == "google" {
		issuer = GoogleIssuerURL
	}
	if issuer == "" {
		return nil, fmt.Errorf("oidc provider %q requires issuer_url", name)
	}
	if strings.TrimSpace(cfg.ClientID) == "" || strings.TrimSpace(cfg.ClientSecret) == "" {
		return nil, fmt.Errorf("oidc provider %q requires client_id and client_secret", name)
	}
	scopes := make([]string, 0, len(cfg.Scopes)+1)
	if len(cfg.Scopes) == 0 {
		scopes = []string{oidc.ScopeOpenID, "email", "profile"}
	} else {
		hasOpenID := false
		for _, s := range cfg.Scopes {
			trimmed := strings.TrimSpace(s)
			if trimmed == "" {
				continue
			}
			if trimmed == oidc.ScopeOpenID {
				hasOpenID = true
			}
			scopes = append(scopes, trimmed)
		}
		if !hasOpenID {
			scopes = append([]string{oidc.ScopeOpenID}, scopes...)
		}
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &OIDCProvider{
		name:         name,
		issuerURL:    issuer,
		clientID:     cfg.ClientID,
		clientSecret: cfg.ClientSecret,
		redirectURL:  cfg.RedirectURL,
		scopes:       scopes,
		httpClient:   client,
	}, nil
}

// Type returns "oidc".
func (p *OIDCProvider) Type() string {
	return "oidc"
}

func (p *OIDCProvider) ensureDiscovered(ctx context.Context) (*oauth2.Config, *oidc.IDTokenVerifier, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.oauthCfg != nil && p.verifier != nil {
		return p.oauthCfg, p.verifier, nil
	}

	discCtx, cancel := context.WithTimeout(ctx, oidcDiscoveryTimeout)
	defer cancel()
	discCtx = oidc.ClientContext(discCtx, p.httpClient)

	provider, err := oidc.NewProvider(discCtx, p.issuerURL)
	if err != nil {
		return nil, nil, fmt.Errorf("oidc discovery for %q failed: %w", p.name, err)
	}

	p.oauthCfg = &oauth2.Config{
		ClientID:     p.clientID,
		ClientSecret: p.clientSecret,
		RedirectURL:  p.redirectURL,
		Endpoint:     provider.Endpoint(),
		Scopes:       p.scopes,
	}
	p.verifier = provider.Verifier(&oidc.Config{ClientID: p.clientID})
	return p.oauthCfg, p.verifier, nil
}

// AuthURL builds the OIDC authorization URL with state, PKCE S256 challenge derived from CodeVerifier, and nonce.
func (p *OIDCProvider) AuthURL(ctx context.Context, opts AuthOptions) (string, error) {
	oauthCfg, _, err := p.ensureDiscovered(ctx)
	if err != nil {
		return "", err
	}
	options := []oauth2.AuthCodeOption{}
	if opts.CodeVerifier != "" {
		options = append(options, oauth2.S256ChallengeOption(opts.CodeVerifier))
	}
	if opts.Nonce != "" {
		options = append(options, oidc.Nonce(opts.Nonce))
	}
	return oauthCfg.AuthCodeURL(opts.State, options...), nil
}

type oidcClaims struct {
	Email             string `json:"email"`
	EmailVerified     bool   `json:"email_verified"`
	Name              string `json:"name"`
	PreferredUsername string `json:"preferred_username"`
}

// Exchange exchanges an authorization code, verifies the ID token signature and nonce,
// and returns the normalized identity.
func (p *OIDCProvider) Exchange(ctx context.Context, code, codeVerifier, expectedNonce string) (Identity, error) {
	oauthCfg, verifier, err := p.ensureDiscovered(ctx)
	if err != nil {
		return Identity{}, err
	}

	ctx = oidc.ClientContext(ctx, p.httpClient)
	exchangeOpts := []oauth2.AuthCodeOption{}
	if codeVerifier != "" {
		exchangeOpts = append(exchangeOpts, oauth2.VerifierOption(codeVerifier))
	}
	token, err := oauthCfg.Exchange(ctx, code, exchangeOpts...)
	if err != nil {
		return Identity{}, fmt.Errorf("oidc token exchange for %q: %w", p.name, err)
	}

	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || strings.TrimSpace(rawIDToken) == "" {
		return Identity{}, fmt.Errorf("oidc response for %q missing id_token", p.name)
	}

	idToken, err := verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return Identity{}, fmt.Errorf("oidc verify id_token for %q: %w", p.name, err)
	}
	if expectedNonce != "" && subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(expectedNonce)) != 1 {
		return Identity{}, fmt.Errorf("oidc nonce mismatch for %q", p.name)
	}
	if strings.TrimSpace(idToken.Subject) == "" {
		return Identity{}, fmt.Errorf("oidc id_token for %q missing subject", p.name)
	}

	var claims oidcClaims
	if err := idToken.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("oidc decode claims for %q: %w", p.name, err)
	}

	email := SanitizeEmail(claims.Email)
	return Identity{
		Provider:      p.name,
		Subject:       idToken.Subject,
		Email:         email,
		EmailVerified: claims.EmailVerified,
		DisplayName:   displayNameFallback(claims.Name, claims.PreferredUsername, email),
	}, nil
}
