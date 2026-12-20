package oauthp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/oauth2"
)

func TestGitHubProviderExchangePrivateEmailAndPKCE(t *testing.T) {
	var seenVerifier string
	var srvURL string

	mux := http.NewServeMux()
	mux.HandleFunc("/login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		seenVerifier = r.FormValue("code_verifier")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "gh-access-token",
			"token_type":   "bearer",
		})
	})
	mux.HandleFunc("/user", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gh-access-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":    123456,
			"login": "octocat",
			"name":  "The Octocat",
			"email": "",
		})
	})
	mux.HandleFunc("/user/emails", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"email": "unverified@example.com", "primary": false, "verified": false},
			{"email": "secondary@example.com", "primary": false, "verified": true},
			{"email": "Primary@Example.COM", "primary": true, "verified": true},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()
	srvURL = srv.URL

	provider, err := NewGitHubProviderWithEndpoints(
		&ProviderConfig{
			Name:         "github",
			Type:         "github",
			ClientID:     "cid",
			ClientSecret: "csecret",
			RedirectURL:  "http://localhost/callback",
			HTTPClient:   srv.Client(),
		},
		oauth2.Endpoint{
			AuthURL:  srvURL + "/login/oauth/authorize",
			TokenURL: srvURL + "/login/oauth/access_token",
		},
		srvURL,
	)
	if err != nil {
		t.Fatalf("NewGitHubProviderWithEndpoints: %v", err)
	}

	authURL, err := provider.AuthURL(context.Background(), AuthOptions{
		State:        "state-1",
		CodeVerifier: "verifier-1",
	})
	if err != nil {
		t.Fatalf("AuthURL: %v", err)
	}
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse authURL: %v", err)
	}
	wantChallenge := oauth2.S256ChallengeFromVerifier("verifier-1")
	if parsed.Query().Get("code_challenge") != wantChallenge || parsed.Query().Get("code_challenge_method") != "S256" {
		t.Fatalf("unexpected PKCE parameters in authURL: %s (want challenge %s)", authURL, wantChallenge)
	}

	identity, err := provider.Exchange(context.Background(), "auth-code", "verifier-1", "")
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if seenVerifier != "verifier-1" {
		t.Fatalf("expected code_verifier verifier-1, got %q", seenVerifier)
	}
	if identity.Provider != "github" || identity.Subject != "123456" {
		t.Fatalf("unexpected identity provider/subject: %+v", identity)
	}
	if identity.Email != "primary@example.com" || !identity.EmailVerified {
		t.Fatalf("expected primary verified lowercased email, got %+v", identity)
	}
	if identity.DisplayName != "The Octocat" {
		t.Fatalf("unexpected display name: %q", identity.DisplayName)
	}
}

func TestGitHubProviderUnverifiedPublicProfileEmail(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok", "token_type": "bearer"})
	})
	mux.HandleFunc("/user", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":    99,
			"login": "tester",
			"email": "Public@Example.com",
		})
	})
	mux.HandleFunc("/user/emails", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"email": "Public@Example.com", "primary": true, "verified": false},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	provider, err := NewGitHubProviderWithEndpoints(
		&ProviderConfig{ClientID: "cid", ClientSecret: "csecret", HTTPClient: srv.Client()},
		oauth2.Endpoint{AuthURL: srv.URL + "/auth", TokenURL: srv.URL + "/token"},
		srv.URL,
	)
	if err != nil {
		t.Fatalf("NewGitHubProviderWithEndpoints: %v", err)
	}

	identity, err := provider.Exchange(context.Background(), "code", "", "")
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if identity.EmailVerified {
		t.Fatal("unverified email from /user/emails must not be marked verified")
	}
	if !strings.EqualFold(identity.Email, "public@example.com") || identity.DisplayName != "tester" {
		t.Fatalf("unexpected identity: %+v", identity)
	}
}

func TestRegistryBuildUnsupportedType(t *testing.T) {
	reg := DefaultRegistry()
	if _, err := reg.Build(context.Background(), &ProviderConfig{Type: "unknown"}); err == nil {
		t.Fatal("expected error for unsupported provider type")
	}
}
