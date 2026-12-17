package config_test

import (
	"os"
	"path/filepath"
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
