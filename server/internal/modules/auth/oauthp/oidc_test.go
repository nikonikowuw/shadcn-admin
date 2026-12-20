package oauthp

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/oauth2"
)

func startMockOIDCServer(t *testing.T, clientID string, claimsFn func(issuer, nonce string) map[string]any) *httptest.Server {
	t.Helper()

	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	jwk := jose.JSONWebKey{
		Key:       &privKey.PublicKey,
		KeyID:     "test-kid-1",
		Algorithm: string(jose.RS256),
		Use:       "sig",
	}
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: privKey},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", jwk.KeyID),
	)
	if err != nil {
		t.Fatalf("NewSigner: %v", err)
	}

	var serverURL string
	lastNonce := "nonce-1"

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 serverURL,
			"authorization_endpoint": serverURL + "/authorize",
			"token_endpoint":         serverURL + "/token",
			"jwks_uri":               serverURL + "/jwks",
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{jwk}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
		payload := claimsFn(serverURL, lastNonce)
		payload["iss"] = serverURL
		payload["aud"] = []string{clientID}
		payload["iat"] = time.Now().Add(-time.Minute).Unix()
		payload["exp"] = time.Now().Add(time.Hour).Unix()

		raw, signErr := jwt.Signed(signer).Claims(payload).Serialize()
		if signErr != nil {
			http.Error(w, signErr.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "oidc-access",
			"token_type":   "Bearer",
			"id_token":     raw,
		})
	})

	srv := httptest.NewServer(mux)
	serverURL = srv.URL
	t.Cleanup(srv.Close)
	return srv
}

func TestOIDCProviderDiscoveryVerifyAndNonce(t *testing.T) {
	srv := startMockOIDCServer(t, "client-abc", func(_, nonce string) map[string]any {
		return map[string]any{
			"sub":            "sub-42",
			"email":          "Alice@Example.COM",
			"email_verified": true,
			"name":           "Alice Doe",
			"nonce":          nonce,
		}
	})

	provider, err := NewOIDCProvider(context.Background(), &ProviderConfig{
		Name:         "corp_sso",
		Type:         "oidc",
		ClientID:     "client-abc",
		ClientSecret: "secret-xyz",
		IssuerURL:    srv.URL,
		RedirectURL:  "http://localhost/callback",
		HTTPClient:   srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewOIDCProvider: %v", err)
	}

	authURL, err := provider.AuthURL(context.Background(), AuthOptions{
		State:        "state-1",
		CodeVerifier: "verifier-1",
		Nonce:        "nonce-1",
	})
	if err != nil {
		t.Fatalf("AuthURL: %v", err)
	}
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse authURL: %v", err)
	}
	wantChallenge := oauth2.S256ChallengeFromVerifier("verifier-1")
	if parsed.Query().Get("nonce") != "nonce-1" || parsed.Query().Get("code_challenge") != wantChallenge {
		t.Fatalf("unexpected nonce/PKCE params in authURL: %s (want challenge %s)", authURL, wantChallenge)
	}

	id, err := provider.Exchange(context.Background(), "code-1", "verifier-1", "nonce-1")
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if id.Provider != "corp_sso" || id.Subject != "sub-42" || id.Email != "alice@example.com" || !id.EmailVerified || id.DisplayName != "Alice Doe" {
		t.Fatalf("unexpected OIDC identity: %+v", id)
	}

	if _, err := provider.Exchange(context.Background(), "code-1", "verifier-1", "wrong-nonce"); err == nil {
		t.Fatal("expected nonce mismatch error")
	}
}

func TestOIDCProviderGoogleDefaults(t *testing.T) {
	p, err := NewOIDCProvider(context.Background(), &ProviderConfig{
		Name:         "google",
		Type:         "oidc",
		ClientID:     "gid",
		ClientSecret: "gsecret",
	})
	if err != nil {
		t.Fatalf("expected google preset to default issuer_url, got err: %v", err)
	}
	oidcP := p.(*OIDCProvider)
	if oidcP.issuerURL != GoogleIssuerURL {
		t.Fatalf("expected Google issuer %q, got %q", GoogleIssuerURL, oidcP.issuerURL)
	}
	if len(oidcP.scopes) != 3 || oidcP.scopes[0] != "openid" {
		t.Fatalf("unexpected default scopes: %v", oidcP.scopes)
	}
}
