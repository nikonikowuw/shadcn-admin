package oauthp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
)

const (
	defaultGitHubAPIBase   = "https://api.github.com"
	maxGitHubResponseBytes = 1 << 20
)

// GitHubProvider implements OAuth 2.0 login against GitHub or GitHub-compatible endpoints.
type GitHubProvider struct {
	name       string
	oauthCfg   *oauth2.Config
	apiBaseURL string
	httpClient *http.Client
}

// NewGitHubProvider constructs a GitHub OAuth 2.0 provider using default GitHub endpoints.
func NewGitHubProvider(_ context.Context, cfg *ProviderConfig) (Provider, error) {
	return NewGitHubProviderWithEndpoints(cfg, github.Endpoint, defaultGitHubAPIBase)
}

// NewGitHubProviderWithEndpoints constructs a GitHub provider with custom OAuth/API URLs (useful for testing).
func NewGitHubProviderWithEndpoints(cfg *ProviderConfig, endpoint oauth2.Endpoint, apiBaseURL string) (*GitHubProvider, error) {
	if cfg == nil {
		return nil, errors.New("github oauth config is required")
	}
	if strings.TrimSpace(cfg.ClientID) == "" || strings.TrimSpace(cfg.ClientSecret) == "" {
		return nil, errors.New("github oauth requires client_id and client_secret")
	}
	scopes := cfg.Scopes
	if len(scopes) == 0 {
		scopes = []string{"read:user", "user:email"}
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	name := strings.ToLower(strings.TrimSpace(cfg.Name))
	if name == "" {
		name = "github"
	}
	return &GitHubProvider{
		name: name,
		oauthCfg: &oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			RedirectURL:  cfg.RedirectURL,
			Scopes:       scopes,
			Endpoint:     endpoint,
		},
		apiBaseURL: strings.TrimRight(apiBaseURL, "/"),
		httpClient: client,
	}, nil
}

// Type returns "github".
func (p *GitHubProvider) Type() string {
	return "github"
}

// AuthURL builds the GitHub authorization URL with state and PKCE S256 challenge derived from CodeVerifier.
func (p *GitHubProvider) AuthURL(_ context.Context, opts AuthOptions) (string, error) {
	options := []oauth2.AuthCodeOption{}
	if opts.CodeVerifier != "" {
		options = append(options, oauth2.S256ChallengeOption(opts.CodeVerifier))
	}
	return p.oauthCfg.AuthCodeURL(opts.State, options...), nil
}

type githubUserPayload struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type githubEmailPayload struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}

// Exchange exchanges an authorization code for a token and returns the normalized GitHub identity.
func (p *GitHubProvider) Exchange(ctx context.Context, code, codeVerifier, _ string) (Identity, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, p.httpClient)

	exchangeOpts := []oauth2.AuthCodeOption{}
	if codeVerifier != "" {
		exchangeOpts = append(exchangeOpts, oauth2.VerifierOption(codeVerifier))
	}
	token, err := p.oauthCfg.Exchange(ctx, code, exchangeOpts...)
	if err != nil {
		return Identity{}, fmt.Errorf("github token exchange: %w", err)
	}

	var user githubUserPayload
	if err := p.getJSON(ctx, token.AccessToken, p.apiBaseURL+"/user", &user); err != nil {
		return Identity{}, fmt.Errorf("github fetch user: %w", err)
	}
	if user.ID <= 0 {
		return Identity{}, errors.New("github user response missing valid id")
	}

	// Always verify email ownership via /user/emails rather than trusting the public
	// profile field on /user, which is not guaranteed to be verified.
	email, verified := p.resolveVerifiedEmail(ctx, token.AccessToken)
	if email == "" {
		email = SanitizeEmail(user.Email)
	}

	return Identity{
		Provider:      p.name,
		Subject:       strconv.FormatInt(user.ID, 10),
		Email:         email,
		EmailVerified: verified,
		DisplayName:   displayNameFallback(user.Name, user.Login, email),
	}, nil
}

func (p *GitHubProvider) resolveVerifiedEmail(ctx context.Context, accessToken string) (email string, verified bool) {
	var emails []githubEmailPayload
	if err := p.getJSON(ctx, accessToken, p.apiBaseURL+"/user/emails", &emails); err != nil {
		return "", false
	}
	var fallback string
	for _, entry := range emails {
		addr := SanitizeEmail(entry.Email)
		if addr == "" || !entry.Verified {
			continue
		}
		if entry.Primary {
			return addr, true
		}
		if fallback == "" {
			fallback = addr
		}
	}
	if fallback != "" {
		return fallback, true
	}
	return "", false
}

func (p *GitHubProvider) getJSON(ctx context.Context, accessToken, endpoint string, target any) (err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("unexpected github api status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxGitHubResponseBytes))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, target)
}
