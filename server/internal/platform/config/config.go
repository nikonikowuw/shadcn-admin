// Package config loads layered application configuration using koanf/v2
// (defaults -> YAML file -> environment variables) and validates it fail-fast.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/joho/godotenv"
	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/env"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/providers/structs"
	"github.com/knadh/koanf/v2"
)

const envPrefix = "TIANSHU_"

// devDefaultJWTSecret is the placeholder shipped in server/configs/config.yaml for local development.
const devDefaultJWTSecret = "dev-only-change-me-at-least-32-bytes-secret" //nolint:gosec // G101: placeholder constant used to reject insecure defaults

// Config is the root validated configuration structure for Tianshu.
type Config struct {
	App      AppConfig      `koanf:"app" validate:"required"`
	Server   ServerConfig   `koanf:"server" validate:"required"`
	Database DatabaseConfig `koanf:"database" validate:"required"`
	Auth     AuthConfig     `koanf:"auth" validate:"required"`
	Task     TaskConfig     `koanf:"task" validate:"required"`
	Storage  StorageConfig  `koanf:"storage" validate:"required"`
	Log      LogConfig      `koanf:"log" validate:"required"`
}

// AppConfig defines top-level application identity and runtime environment.
type AppConfig struct {
	Name string `koanf:"name" validate:"required"`
	Env  string `koanf:"env" validate:"required,oneof=development test production"`
}

// ServerConfig controls HTTP listener, timeouts, CORS/CSRF, and in-memory rate limits.
type ServerConfig struct {
	Host               string        `koanf:"host" validate:"required"`
	Port               int           `koanf:"port" validate:"required,min=1,max=65535"`
	ReadTimeout        time.Duration `koanf:"read_timeout" validate:"required,gt=0"`
	WriteTimeout       time.Duration `koanf:"write_timeout" validate:"required,gt=0"`
	IdleTimeout        time.Duration `koanf:"idle_timeout" validate:"required,gt=0"`
	ShutdownTimeout    time.Duration `koanf:"shutdown_timeout" validate:"required,gt=0"`
	CORSAllowedOrigins []string      `koanf:"cors_allowed_origins"`
	CSRFAllowedOrigins []string      `koanf:"csrf_allowed_origins"`
	RateLimitRPS       float64       `koanf:"rate_limit_rps" validate:"gt=0"`
	RateLimitBurst     int           `koanf:"rate_limit_burst" validate:"gte=1"`
	// AuthRateLimitRPS and AuthRateLimitBurst apply a stricter per-IP token bucket on
	// credential endpoints (/auth/login, /auth/register, /auth/setup) to blunt brute force.
	AuthRateLimitRPS   float64 `koanf:"auth_rate_limit_rps" validate:"gt=0"`
	AuthRateLimitBurst int     `koanf:"auth_rate_limit_burst" validate:"gte=1"`
	// RateLimitBackend selects per-process memory buckets (single node) or shared PostgreSQL buckets (multi-replica).
	RateLimitBackend string `koanf:"rate_limit_backend" validate:"required,oneof=memory postgres"`
	// MetricsEnabled mounts the Prometheus scrape endpoint at GET /metrics.
	MetricsEnabled bool `koanf:"metrics_enabled"`
	// MetricsToken, when non-empty, requires Authorization: Bearer <token> on /metrics.
	MetricsToken string `koanf:"metrics_token"`
	// TrustedProxies lists reverse-proxy IPs or CIDRs whose X-Forwarded-For headers are honored.
	TrustedProxies []string `koanf:"trusted_proxies"`
}

// Address returns the formatted host:port listen address (bracketing IPv6 literals).
func (s *ServerConfig) Address() string {
	return net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
}

// DatabaseConfig configures the PostgreSQL connection pool and migration behavior.
type DatabaseConfig struct {
	DSN             string        `koanf:"dsn" validate:"required"`
	MaxConns        int32         `koanf:"max_conns" validate:"gte=1"`
	MinConns        int32         `koanf:"min_conns" validate:"gte=0"`
	MaxConnLifetime time.Duration `koanf:"max_conn_lifetime" validate:"gt=0"`
	MaxConnIdleTime time.Duration `koanf:"max_conn_idle_time" validate:"gt=0"`
	AutoMigrate     bool          `koanf:"auto_migrate"`
}

// AuthConfig configures JWT issuance, refresh token TTL, cookie security, and optional OAuth/OIDC login.
type AuthConfig struct {
	JWTSecret       string        `koanf:"jwt_secret" validate:"required,min=32"`
	JWTIssuer       string        `koanf:"jwt_issuer" validate:"required"`
	AccessTokenTTL  time.Duration `koanf:"access_token_ttl" validate:"required,gt=0"`
	RefreshTokenTTL time.Duration `koanf:"refresh_token_ttl" validate:"required,gt=0"`
	CookieSecure    bool          `koanf:"cookie_secure"`
	OAuth           *OAuthConfig  `koanf:"oauth"`
}

// OAuthConfig configures optional third-party OAuth/OIDC login providers.
type OAuthConfig struct {
	Enabled              bool   `koanf:"enabled"`
	CallbackBaseURL      string `koanf:"callback_base_url"`
	FrontendRedirectBase string `koanf:"frontend_redirect_base"`
	// EncryptionKey encrypts OAuth client secrets persisted via the admin console.
	// When empty in development/test, a domain-separated key derived from jwt_secret is used.
	EncryptionKey string                         `koanf:"encryption_key"`
	Providers     map[string]OAuthProviderConfig `koanf:"providers"`
}

// OAuthProviderConfig configures a single OAuth/OIDC provider entry.
// The map key identifies the provider in routes and user_identities.provider.
type OAuthProviderConfig struct {
	Enabled      bool     `koanf:"enabled"`
	Type         string   `koanf:"type"`
	DisplayName  string   `koanf:"display_name"`
	ClientID     string   `koanf:"client_id"`
	ClientSecret string   `koanf:"client_secret"`
	IssuerURL    string   `koanf:"issuer_url"`
	RedirectURL  string   `koanf:"redirect_url"`
	Scopes       []string `koanf:"scopes"`
}

// TaskConfig configures the River-backed async task center, artifact storage, and SSE heartbeat.
type TaskConfig struct {
	WorkerEnabled      bool          `koanf:"worker_enabled"`
	DefaultConcurrency int           `koanf:"default_concurrency" validate:"gte=1"`
	ExportConcurrency  int           `koanf:"export_concurrency" validate:"gte=1"`
	ArtifactDir        string        `koanf:"artifact_dir" validate:"required"`
	ArtifactTTL        time.Duration `koanf:"artifact_ttl" validate:"required,gt=0"`
	SSEHeartbeat       time.Duration `koanf:"sse_heartbeat" validate:"required,gt=0"`
}

// StorageConfig configures the binary object storage backend and upload limits.
// Driver=local writes to local_dir; driver=s3 shares objects across replicas via S3Config.
type StorageConfig struct {
	Driver           string        `koanf:"driver" validate:"required,oneof=local s3"`
	LocalDir         string        `koanf:"local_dir"`
	MaxUploadBytes   int64         `koanf:"max_upload_bytes" validate:"gte=1024"`
	MaxAvatarBytes   int64         `koanf:"max_avatar_bytes" validate:"gte=1024"`
	DefaultExportTTL time.Duration `koanf:"default_export_ttl" validate:"gt=0"`
	S3               S3Config      `koanf:"s3"`
}

// S3Config configures an S3-compatible object store used when storage.driver=s3.
type S3Config struct {
	Endpoint        string `koanf:"endpoint"`
	Region          string `koanf:"region"`
	Bucket          string `koanf:"bucket"`
	AccessKeyID     string `koanf:"access_key_id"`
	SecretAccessKey string `koanf:"secret_access_key"`
	PathStyle       bool   `koanf:"path_style"`
	Prefix          string `koanf:"prefix"`
}

// LogConfig configures structured slog output level and format.
type LogConfig struct {
	Level  string `koanf:"level" validate:"required,oneof=debug info warn error"`
	Format string `koanf:"format" validate:"required,oneof=text json"`
}

// Default returns baseline configuration values before file and environment overrides.
func Default() Config {
	return Config{
		App: AppConfig{
			Name: "tianshu",
			Env:  "development",
		},
		Server: ServerConfig{
			Host:               "127.0.0.1",
			Port:               8080,
			ReadTimeout:        15 * time.Second,
			WriteTimeout:       30 * time.Second,
			IdleTimeout:        60 * time.Second,
			ShutdownTimeout:    10 * time.Second,
			CORSAllowedOrigins: []string{"http://localhost:5173"},
			CSRFAllowedOrigins: []string{"http://localhost:5173", "http://localhost:8080"},
			RateLimitRPS:       20,
			RateLimitBurst:     40,
			AuthRateLimitRPS:   0.2,
			AuthRateLimitBurst: 10,
			RateLimitBackend:   "memory",
			MetricsEnabled:     true,
			TrustedProxies:     []string{},
		},
		Database: DatabaseConfig{
			MaxConns:        20,
			MinConns:        2,
			MaxConnLifetime: time.Hour,
			MaxConnIdleTime: 15 * time.Minute,
			AutoMigrate:     false,
		},
		Auth: AuthConfig{
			JWTIssuer:       "tianshu",
			AccessTokenTTL:  15 * time.Minute,
			RefreshTokenTTL: 7 * 24 * time.Hour,
			CookieSecure:    true,
			OAuth: &OAuthConfig{
				Enabled:              false,
				FrontendRedirectBase: "/",
				Providers:            map[string]OAuthProviderConfig{},
			},
		},
		Task: TaskConfig{
			WorkerEnabled:      true,
			DefaultConcurrency: 10,
			ExportConcurrency:  2,
			ArtifactDir:        "./data/task-artifacts",
			ArtifactTTL:        24 * time.Hour,
			SSEHeartbeat:       20 * time.Second,
		},
		Storage: StorageConfig{
			Driver:           "local",
			LocalDir:         "./data/storage",
			MaxUploadBytes:   20 << 20,
			MaxAvatarBytes:   2 << 20,
			DefaultExportTTL: 7 * 24 * time.Hour,
			S3: S3Config{
				Region:    "us-east-1",
				PathStyle: true,
			},
		},
		Log: LogConfig{
			Level:  "info",
			Format: "json",
		},
	}
}

// LoadOptions specifies optional config and dotenv file paths.
type LoadOptions struct {
	ConfigFile string
	DotEnvFile string
}

// Load merges defaults, optional YAML config, and TIANSHU_* environment variables,
// then performs fail-fast validation.
func Load(opts LoadOptions) (Config, error) {
	// Load optional .env without overwriting already-exported OS environment variables.
	if opts.DotEnvFile != "" {
		if err := godotenv.Load(opts.DotEnvFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("load dotenv file %s: %w", opts.DotEnvFile, err)
		}
	}

	k := koanf.New(".")

	if err := k.Load(structs.Provider(Default(), "koanf"), nil); err != nil {
		return Config{}, fmt.Errorf("load config defaults: %w", err)
	}

	if opts.ConfigFile != "" {
		if _, statErr := os.Stat(opts.ConfigFile); statErr == nil {
			if loadErr := k.Load(file.Provider(opts.ConfigFile), yaml.Parser()); loadErr != nil {
				return Config{}, fmt.Errorf("load yaml config %s: %w", opts.ConfigFile, loadErr)
			}
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return Config{}, fmt.Errorf("stat config file %s: %w", opts.ConfigFile, statErr)
		}
	}

	if err := k.Load(env.Provider(envPrefix, ".", func(s string) string {
		trimmed := strings.TrimPrefix(s, envPrefix)
		return strings.ReplaceAll(strings.ToLower(trimmed), "__", ".")
	}), nil); err != nil {
		return Config{}, fmt.Errorf("load env config: %w", err)
	}

	var cfg Config
	if err := k.Unmarshal("", &cfg); err != nil {
		return Config{}, fmt.Errorf("unmarshal config: %w", err)
	}

	if err := Validate(&cfg); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// Validate checks structural and production safety invariants on cfg.
func Validate(cfg *Config) error {
	v := validator.New()
	if err := v.Struct(cfg); err != nil {
		return fmt.Errorf("validate config: %w", err)
	}
	if cfg.Database.MinConns > cfg.Database.MaxConns {
		return errors.New("validate config: database.min_conns must not exceed database.max_conns")
	}
	if err := validateTrustedProxies(cfg.Server.TrustedProxies); err != nil {
		return err
	}
	if cfg.Storage.MaxAvatarBytes > cfg.Storage.MaxUploadBytes {
		return errors.New("validate config: storage.max_avatar_bytes must not exceed storage.max_upload_bytes")
	}
	if err := validateStorageConfig(&cfg.Storage); err != nil {
		return err
	}
	if cfg.Storage.Driver == "s3" {
		if err := validateHTTPURL("storage.s3.endpoint", cfg.Storage.S3.Endpoint, cfg.App.Env == "production"); err != nil {
			return err
		}
	}
	if err := validateOAuthConfig(cfg.Auth.OAuth, cfg.App.Env == "production"); err != nil {
		return err
	}
	if cfg.App.Env == "production" {
		if !cfg.Auth.CookieSecure {
			return errors.New("validate config: auth.cookie_secure must be true in production")
		}
		if cfg.Database.AutoMigrate {
			return errors.New("validate config: database.auto_migrate must be false in production; run migrations with -migrate-only")
		}
		if strings.TrimSpace(cfg.Auth.JWTSecret) == devDefaultJWTSecret {
			return errors.New("validate config: auth.jwt_secret must not use the development default in production")
		}
	}
	return nil
}

// validateStorageConfig enforces driver-specific required fields so misconfiguration fails at startup.
func validateStorageConfig(cfg *StorageConfig) error {
	switch cfg.Driver {
	case "local":
		if strings.TrimSpace(cfg.LocalDir) == "" {
			return errors.New("validate config: storage.local_dir is required when storage.driver=local")
		}
	case "s3":
		if strings.TrimSpace(cfg.S3.Endpoint) == "" {
			return errors.New("validate config: storage.s3.endpoint is required when storage.driver=s3")
		}
		if strings.TrimSpace(cfg.S3.Bucket) == "" {
			return errors.New("validate config: storage.s3.bucket is required when storage.driver=s3")
		}
		if strings.TrimSpace(cfg.S3.AccessKeyID) == "" || strings.TrimSpace(cfg.S3.SecretAccessKey) == "" {
			return errors.New("validate config: storage.s3.access_key_id and secret_access_key are required when storage.driver=s3")
		}
	}
	return nil
}

var oauthProviderKeyRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// validateOAuthConfig verifies OAuth/OIDC settings only when auth.oauth.enabled is true
// so deployments that do not use OAuth remain zero-config.
func validateOAuthConfig(cfg *OAuthConfig, isProd bool) error {
	if cfg == nil {
		return nil
	}
	if key := strings.TrimSpace(cfg.EncryptionKey); key != "" && len(key) < 32 {
		return errors.New("validate config: auth.oauth.encryption_key must be at least 32 characters")
	}
	if !cfg.Enabled {
		return nil
	}
	if base := strings.TrimSpace(cfg.FrontendRedirectBase); base != "" {
		if err := validateFrontendRedirectBase(base, isProd); err != nil {
			return err
		}
	}
	if base := strings.TrimSpace(cfg.CallbackBaseURL); base != "" {
		if err := validateHTTPURL("auth.oauth.callback_base_url", base, isProd); err != nil {
			return err
		}
	}
	for key := range cfg.Providers {
		p := cfg.Providers[key]
		if !oauthProviderKeyRe.MatchString(key) {
			return fmt.Errorf("validate config: auth.oauth.providers key %q must match %s", key, oauthProviderKeyRe.String())
		}
		if !p.Enabled {
			continue
		}
		if strings.TrimSpace(p.ClientID) == "" || strings.TrimSpace(p.ClientSecret) == "" {
			return fmt.Errorf("validate config: auth.oauth.providers.%s requires client_id and client_secret", key)
		}
		effType := strings.ToLower(strings.TrimSpace(p.Type))
		if effType == "" {
			switch key {
			case "github":
				effType = "github"
			case "google":
				effType = "oidc"
			default:
				return fmt.Errorf("validate config: auth.oauth.providers.%s.type is required", key)
			}
		}
		if effType == "oidc" {
			issuer := strings.TrimSpace(p.IssuerURL)
			if issuer == "" && key == "google" {
				issuer = "https://accounts.google.com"
			}
			if issuer == "" {
				return fmt.Errorf("validate config: auth.oauth.providers.%s.issuer_url is required for oidc providers", key)
			}
			if err := validateHTTPURL("auth.oauth.providers."+key+".issuer_url", issuer, isProd); err != nil {
				return err
			}
		}
		if redirect := strings.TrimSpace(p.RedirectURL); redirect != "" {
			if err := validateHTTPURL("auth.oauth.providers."+key+".redirect_url", redirect, isProd); err != nil {
				return err
			}
		} else if strings.TrimSpace(cfg.CallbackBaseURL) == "" {
			return fmt.Errorf("validate config: auth.oauth.callback_base_url or auth.oauth.providers.%s.redirect_url is required", key)
		}
	}
	return nil
}

func validateHTTPURL(field, raw string, requireHTTPS bool) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("validate config: %s must be a valid http(s) URL", field)
	}
	if requireHTTPS && u.Scheme != "https" {
		return fmt.Errorf("validate config: %s must use https in production", field)
	}
	return nil
}

func validateFrontendRedirectBase(raw string, requireHTTPS bool) error {
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		return nil
	}
	return validateHTTPURL("auth.oauth.frontend_redirect_base", raw, requireHTTPS)
}

// validateTrustedProxies accepts only bare IPs or CIDR prefixes to keep proxy trust explicit and unambiguous.
func validateTrustedProxies(proxies []string) error {
	for i, raw := range proxies {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			return fmt.Errorf("validate config: server.trusted_proxies[%d] must not be empty", i)
		}
		if _, err := netip.ParsePrefix(entry); err == nil {
			continue
		}
		addr, err := netip.ParseAddr(entry)
		if err != nil || addr.Zone() != "" {
			return fmt.Errorf("validate config: server.trusted_proxies[%d] %q must be a valid IP or CIDR", i, raw)
		}
	}
	return nil
}
