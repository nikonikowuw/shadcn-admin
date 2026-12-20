package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"tianshu/server/internal/modules/sysconfig"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/config"
)

type stubConfigStore struct {
	sysconfig.Store
	values map[string]string
	err    error
}

func (s *stubConfigStore) GetConfigByKey(_ context.Context, key string) (sysconfig.ConfigDTO, error) {
	if s.err != nil {
		return sysconfig.ConfigDTO{}, s.err
	}
	v, ok := s.values[strings.ToLower(strings.TrimSpace(key))]
	if !ok {
		return sysconfig.ConfigDTO{}, apperr.NotFound(apperr.CodeNotFound, "not found")
	}
	return sysconfig.ConfigDTO{Key: key, Value: v}, nil
}

func TestSysconfigPolicyClampingFallbacksAndFailClosed(t *testing.T) {
	ctx := context.Background()
	cfg := &config.Config{
		Auth: config.AuthConfig{
			RefreshTokenTTL: 45 * time.Minute,
		},
		Storage: config.StorageConfig{
			MaxUploadBytes:   10 << 20,
			MaxAvatarBytes:   1 << 20,
			DefaultExportTTL: 48 * time.Hour,
		},
		Task: config.TaskConfig{
			ArtifactTTL: 900 * time.Hour,
		},
	}

	// Unseeded keys fall back to exact startup config values.
	emptyAdapter := sysconfigPolicy{svc: sysconfig.NewService(&stubConfigStore{values: map[string]string{}}), cfg: cfg}
	if got := emptyAdapter.RefreshTokenTTL(ctx); got != 45*time.Minute {
		t.Fatalf("RefreshTokenTTL fallback = %v, want 45m", got)
	}
	if got := emptyAdapter.SessionTTLDisplay(ctx); got != "45m" {
		t.Fatalf("SessionTTLDisplay fallback = %q, want 45m", got)
	}
	if got := emptyAdapter.TaskArtifactTTL(ctx); got != 900*time.Hour {
		t.Fatalf("TaskArtifactTTL fallback = %v, want 900h", got)
	}
	lim := emptyAdapter.StorageLimits(ctx)
	if lim.MaxUploadBytes != 10<<20 || lim.MaxAvatarBytes != 1<<20 || lim.DefaultExportTTL != 48*time.Hour {
		t.Fatalf("StorageLimits fallback = %+v", lim)
	}

	// Out-of-order paired values in DB are clamped safely at runtime.
	clampedAdapter := sysconfigPolicy{
		svc: sysconfig.NewService(&stubConfigStore{values: map[string]string{
			"security.password_min_length":     "12",
			"security.password_require_digit":  "true",
			"security.login_max_attempts":      "4",
			"security.login_lock_base_seconds": "120",
			"security.login_lock_max_seconds":  "60",
			"storage.max_upload_bytes":         "4096",
			"storage.max_avatar_bytes":         "8192",
			"storage.default_export_ttl_hours": "12",
			"auth.refresh_token_ttl_hours":     "24",
			"task.artifact_ttl_hours":          "6",
			"retention.audit_log_days":         "60",
			"retention.notification_days":      "14",
			"security.allowed_email_domains":   `["corp.com"]`,
		}}),
		cfg: cfg,
	}
	pw, err := clampedAdapter.PasswordPolicy(ctx)
	if err != nil || pw.MinLength != 12 || !pw.RequireDigit {
		t.Fatalf("PasswordPolicy = %+v, err=%v", pw, err)
	}
	guard := clampedAdapter.LoginGuardPolicy(ctx)
	if guard.MaxAttempts != 4 || guard.BaseDelay != 120*time.Second || guard.MaxDelay != 120*time.Second {
		t.Fatalf("LoginGuardPolicy clamping = %+v", guard)
	}
	clampedLim := clampedAdapter.StorageLimits(ctx)
	if clampedLim.MaxUploadBytes != 4096 || clampedLim.MaxAvatarBytes != 4096 || clampedLim.DefaultExportTTL != 12*time.Hour {
		t.Fatalf("StorageLimits clamping = %+v", clampedLim)
	}
	if clampedAdapter.RefreshTokenTTL(ctx) != 24*time.Hour || clampedAdapter.SessionTTLDisplay(ctx) != "1d" {
		t.Fatalf("RefreshTokenTTL/Display mismatch: ttl=%v display=%q", clampedAdapter.RefreshTokenTTL(ctx), clampedAdapter.SessionTTLDisplay(ctx))
	}
	if clampedAdapter.TaskArtifactTTL(ctx) != 6*time.Hour {
		t.Fatalf("TaskArtifactTTL = %v, want 6h", clampedAdapter.TaskArtifactTTL(ctx))
	}
	if clampedAdapter.AuditLogRetention(ctx) != 60*24*time.Hour || clampedAdapter.NotificationRetention(ctx) != 14*24*time.Hour {
		t.Fatalf("retention mismatch: audit=%v notif=%v", clampedAdapter.AuditLogRetention(ctx), clampedAdapter.NotificationRetention(ctx))
	}
	if doms, domErr := clampedAdapter.AllowedEmailDomains(ctx); domErr != nil || len(doms) != 1 || doms[0] != "corp.com" {
		t.Fatalf("AllowedEmailDomains = %v, err=%v", doms, domErr)
	}

	// Malformed domain allowlist and DB errors fail closed instead of opening registration.
	corruptAdapter := sysconfigPolicy{
		svc: sysconfig.NewService(&stubConfigStore{values: map[string]string{
			"security.allowed_email_domains": `["corp.com"`,
		}}),
		cfg: cfg,
	}
	if _, domErr := corruptAdapter.AllowedEmailDomains(ctx); domErr == nil {
		t.Fatal("expected corrupted allowed_email_domains to return error (fail closed)")
	}

	errAdapter := sysconfigPolicy{
		svc: sysconfig.NewService(&stubConfigStore{err: errors.New("db down")}),
		cfg: cfg,
	}
	if _, pwErr := errAdapter.PasswordPolicy(ctx); pwErr == nil {
		t.Fatal("expected PasswordPolicy DB error to fail closed")
	}
	if _, domErr := errAdapter.AllowedEmailDomains(ctx); domErr == nil {
		t.Fatal("expected AllowedEmailDomains DB error to fail closed")
	}
}
