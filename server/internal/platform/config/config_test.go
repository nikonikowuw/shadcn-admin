package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tianshu/server/internal/platform/config"
)

func TestLoadLayeredPrecedence(t *testing.T) {
	dir := t.TempDir()
	yamlPath := filepath.Join(dir, "config.yaml")

	yamlContent := `
app:
  env: test
server:
  port: 9090
  trusted_proxies:
    - 10.0.0.0/8
    - 192.0.2.10
    - ::1
database:
  dsn: postgres://yaml-user:pass@localhost:5432/yaml_db
auth:
  jwt_secret: yaml-secret-value-must-be-at-least-32-chars
  cookie_secure: false
log:
  level: warn
  format: text
`
	if err := os.WriteFile(yamlPath, []byte(yamlContent), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}

	t.Setenv("TIANSHU_SERVER__PORT", "9191")
	t.Setenv("TIANSHU_DATABASE__DSN", "postgres://env-user:pass@localhost:5432/env_db")
	t.Setenv("TIANSHU_AUTH__ACCESS_TOKEN_TTL", "20m")

	cfg, err := config.Load(config.LoadOptions{ConfigFile: yamlPath})
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}

	if cfg.Server.Port != 9191 {
		t.Fatalf("expected env override port 9191, got %d", cfg.Server.Port)
	}
	if cfg.Database.DSN != "postgres://env-user:pass@localhost:5432/env_db" {
		t.Fatalf("expected env override dsn, got %q", cfg.Database.DSN)
	}
	if cfg.Auth.AccessTokenTTL != 20*time.Minute {
		t.Fatalf("expected env override access_token_ttl 20m, got %v", cfg.Auth.AccessTokenTTL)
	}
	if cfg.Log.Level != "warn" {
		t.Fatalf("expected yaml log.level warn, got %q", cfg.Log.Level)
	}
	if len(cfg.Server.TrustedProxies) != 3 || cfg.Server.TrustedProxies[0] != "10.0.0.0/8" || cfg.Server.TrustedProxies[2] != "::1" {
		t.Fatalf("unexpected trusted_proxies loaded from yaml: %+v", cfg.Server.TrustedProxies)
	}
}

func TestLoadFailFastOnMissingRequiredAndProdInvariants(t *testing.T) {
	if _, err := config.Load(config.LoadOptions{}); err == nil {
		t.Fatal("expected fail-fast validation error when database.dsn and jwt_secret are missing")
	}

	t.Setenv("TIANSHU_APP__ENV", "production")
	t.Setenv("TIANSHU_DATABASE__DSN", "postgres://u:p@localhost:5432/db")
	t.Setenv("TIANSHU_AUTH__JWT_SECRET", "prod-secret-value-must-be-at-least-32-chars")
	t.Setenv("TIANSHU_AUTH__COOKIE_SECURE", "false")

	if _, err := config.Load(config.LoadOptions{}); err == nil {
		t.Fatal("expected production invariant error when cookie_secure=false")
	}
}

func validProductionConfig() config.Config {
	cfg := config.Default()
	cfg.App.Env = "production"
	cfg.Database.DSN = "postgres://u:p@localhost:5432/db"
	cfg.Database.AutoMigrate = false
	cfg.Auth.JWTSecret = "prod-secret-value-must-be-at-least-32-chars"
	cfg.Auth.CookieSecure = true
	return cfg
}

func TestValidateProductionInvariants(t *testing.T) {
	cfg := validProductionConfig()
	if err := config.Validate(&cfg); err != nil {
		t.Fatalf("expected valid production config, got %v", err)
	}

	autoMigrate := cfg
	autoMigrate.Database.AutoMigrate = true
	if err := config.Validate(&autoMigrate); err == nil || !strings.Contains(err.Error(), "auto_migrate") {
		t.Fatalf("expected production auto_migrate rejection, got %v", err)
	}

	defaultSecret := cfg
	defaultSecret.Auth.JWTSecret = "dev-only-change-me-at-least-32-bytes-secret"
	if err := config.Validate(&defaultSecret); err == nil || !strings.Contains(err.Error(), "jwt_secret") {
		t.Fatalf("expected production default JWT secret rejection, got %v", err)
	}

	// Development keeps the convenient defaults (auto_migrate + placeholder secret).
	dev := config.Default()
	dev.Database.DSN = "postgres://u:p@localhost:5432/db"
	dev.Database.AutoMigrate = true
	dev.Auth.JWTSecret = "dev-only-change-me-at-least-32-bytes-secret"
	if err := config.Validate(&dev); err != nil {
		t.Fatalf("expected development defaults to validate, got %v", err)
	}
}

func TestValidateTrustedProxies(t *testing.T) {
	cfg := validProductionConfig()
	cfg.Server.TrustedProxies = []string{"10.0.0.0/8", "192.168.1.10", "::1", "2001:db8::/32"}
	if err := config.Validate(&cfg); err != nil {
		t.Fatalf("expected valid trusted_proxies to pass, got %v", err)
	}

	for _, bad := range []string{"", "not-an-ip", "10.0.0.0/33", "192.168.1.1/24/8", "fe80::1%eth0"} {
		invalid := cfg
		invalid.Server.TrustedProxies = []string{bad}
		if err := config.Validate(&invalid); err == nil {
			t.Errorf("expected trusted proxy %q to be rejected", bad)
		}
	}
}

func TestValidateStorageConfig(t *testing.T) {
	cfg := validProductionConfig()
	if err := config.Validate(&cfg); err != nil {
		t.Fatalf("expected default local storage config to validate, got %v", err)
	}

	oversizeAvatar := cfg
	oversizeAvatar.Storage.MaxAvatarBytes = oversizeAvatar.Storage.MaxUploadBytes + 1
	if err := config.Validate(&oversizeAvatar); err == nil {
		t.Fatal("expected max_avatar_bytes > max_upload_bytes to fail")
	}

	unsupportedDriver := cfg
	unsupportedDriver.Storage.Driver = "gcs"
	if err := config.Validate(&unsupportedDriver); err == nil {
		t.Fatal("expected unsupported storage driver to fail validation")
	}

	s3Missing := cfg
	s3Missing.Storage.Driver = "s3"
	if err := config.Validate(&s3Missing); err == nil {
		t.Fatal("expected s3 driver without endpoint/bucket/credentials to fail validation")
	}

	s3Valid := cfg
	s3Valid.Storage.Driver = "s3"
	s3Valid.Storage.S3 = config.S3Config{
		Endpoint:        "https://s3.example.com",
		Region:          "us-east-1",
		Bucket:          "tianshu",
		AccessKeyID:     "minio",
		SecretAccessKey: "miniosecret",
		PathStyle:       true,
	}
	if err := config.Validate(&s3Valid); err != nil {
		t.Fatalf("expected complete s3 storage config to validate, got %v", err)
	}

	s3Insecure := s3Valid
	s3Insecure.Storage.S3.Endpoint = "http://s3.example.com"
	if err := config.Validate(&s3Insecure); err == nil || !strings.Contains(err.Error(), "storage.s3.endpoint") {
		t.Fatalf("expected production s3 endpoint without https to fail, got %v", err)
	}
}

func TestValidateOAuthConfig(t *testing.T) {
	cfg := validProductionConfig()
	// Disabled OAuth skips provider validation completely.
	cfg.Auth.OAuth.Enabled = false
	cfg.Auth.OAuth.Providers = map[string]config.OAuthProviderConfig{
		"github": {Enabled: true},
	}
	if err := config.Validate(&cfg); err != nil {
		t.Fatalf("disabled oauth should ignore incomplete providers, got %v", err)
	}

	// Enabled OAuth requires https callback_base_url in production and credentials on enabled providers.
	cfg.Auth.OAuth.Enabled = true
	cfg.Auth.OAuth.CallbackBaseURL = "http://example.com"
	cfg.Auth.OAuth.Providers = map[string]config.OAuthProviderConfig{
		"github": {Enabled: true, Type: "github", ClientID: "id", ClientSecret: "secret"},
	}
	if err := config.Validate(&cfg); err == nil {
		t.Fatal("expected non-https callback_base_url to fail in production")
	}

	cfg.Auth.OAuth.CallbackBaseURL = "https://example.com"
	if err := config.Validate(&cfg); err != nil {
		t.Fatalf("expected valid https github oauth config in production, got %v", err)
	}

	// Google defaults issuer_url to https://accounts.google.com, while custom oidc requires issuer_url.
	cfg.Auth.OAuth.Providers["google"] = config.OAuthProviderConfig{
		Enabled: true, Type: "oidc", ClientID: "gid", ClientSecret: "gsecret",
	}
	if err := config.Validate(&cfg); err != nil {
		t.Fatalf("expected google oidc preset without explicit issuer_url to validate, got %v", err)
	}

	cfg.Auth.OAuth.Providers["corp_sso"] = config.OAuthProviderConfig{
		Enabled: true, Type: "oidc", ClientID: "cid", ClientSecret: "csecret",
	}
	if err := config.Validate(&cfg); err == nil {
		t.Fatal("expected custom oidc provider without issuer_url to fail validation")
	}

	cfg.Auth.OAuth.Providers["corp_sso"] = config.OAuthProviderConfig{
		Enabled: true, Type: "oidc", IssuerURL: "https://sso.example.com", ClientID: "cid", ClientSecret: "csecret",
	}
	if err := config.Validate(&cfg); err != nil {
		t.Fatalf("expected valid custom oidc config to validate, got %v", err)
	}
}

func TestServerConfigAddressHandlesIPv4AndIPv6(t *testing.T) {
	cases := []struct {
		host string
		port int
		want string
	}{
		{host: "127.0.0.1", port: 8080, want: "127.0.0.1:8080"},
		{host: "0.0.0.0", port: 9090, want: "0.0.0.0:9090"},
		{host: "::1", port: 8080, want: "[::1]:8080"},
		{host: "::", port: 8080, want: "[::]:8080"},
		{host: "localhost", port: 8080, want: "localhost:8080"},
	}
	for _, tc := range cases {
		cfg := config.ServerConfig{Host: tc.host, Port: tc.port}
		if got := cfg.Address(); got != tc.want {
			t.Errorf("Address(%q, %d) = %q, want %q", tc.host, tc.port, got, tc.want)
		}
	}
}
