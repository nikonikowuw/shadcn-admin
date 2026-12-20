package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/asynctask"
	"tianshu/server/internal/modules/auth"
	"tianshu/server/internal/modules/notification"
	"tianshu/server/internal/modules/storage"
	"tianshu/server/internal/modules/sysconfig"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/security"
	platformstorage "tianshu/server/internal/platform/storage"
)

// initStorageBackend builds the file storage backend selected by storage.driver.
func initStorageBackend(cfg *config.StorageConfig) (platformstorage.Store, error) {
	switch cfg.Driver {
	case "", "local":
		return platformstorage.NewLocalDiskStore(cfg.LocalDir)
	case "s3":
		return platformstorage.NewS3Store(&platformstorage.S3Config{
			Endpoint:        cfg.S3.Endpoint,
			Region:          cfg.S3.Region,
			Bucket:          cfg.S3.Bucket,
			AccessKeyID:     cfg.S3.AccessKeyID,
			SecretAccessKey: cfg.S3.SecretAccessKey,
			PathStyle:       cfg.S3.PathStyle,
			Prefix:          cfg.S3.Prefix,
		})
	default:
		return nil, fmt.Errorf("unsupported storage driver: %s", cfg.Driver)
	}
}

// initArtifactStore keeps task artifacts on the shared S3 backend when configured;
// otherwise artifacts stay on local disk under task.artifact_dir.
func initArtifactStore(cfg *config.Config, backend platformstorage.Store) (asynctask.ArtifactStore, error) {
	if cfg.Storage.Driver == "s3" {
		return asynctask.NewArtifactStore(backend), nil
	}
	return asynctask.NewLocalDiskStore(cfg.Task.ArtifactDir)
}

// avatarStorageAdapter bridges auth's narrow AvatarManager contract to the storage module.
type avatarStorageAdapter struct {
	svc *storage.Service
}

func (a avatarStorageAdapter) UploadAvatar(ctx context.Context, userID uuid.UUID, filename string, r io.Reader) (uuid.UUID, error) {
	ownerID := userID
	dto, err := a.svc.Upload(ctx, &storage.UploadParams{
		Category:     storage.CategoryAvatar,
		OriginalName: filename,
		BizType:      "user_avatar",
		BizID:        userID.String(),
		UploadedBy:   &ownerID,
	}, r)
	if err != nil {
		return uuid.Nil, err
	}
	return dto.ID, nil
}

func (a avatarStorageAdapter) MaxAvatarBytes(ctx context.Context) int64 {
	if pol, ok := a.svc.PolicyForContext(ctx, storage.CategoryAvatar); ok {
		return pol.MaxBytes
	}
	return 2 << 20
}

func (a avatarStorageAdapter) SoftDeleteAvatar(ctx context.Context, fileID uuid.UUID) {
	a.svc.SoftDeleteByIDBestEffort(ctx, fileID)
}

// sysconfigPolicy adapts runtime sysconfig entries to auth, user, storage,
// asynctask, auditlog, and notification policy readers.
type sysconfigPolicy struct {
	svc *sysconfig.Service
	cfg *config.Config
	log *slog.Logger
}

func (p sysconfigPolicy) RegistrationEnabled(ctx context.Context) (bool, error) {
	enabled, found, err := p.svc.LookupBool(ctx, "feature.registration_enabled")
	if err != nil {
		return false, err
	}
	if !found {
		return true, nil
	}
	return enabled, nil
}

func (p sysconfigPolicy) OAuthEnabled(ctx context.Context) (enabled, found bool, err error) {
	return p.svc.LookupBool(ctx, "feature.oauth_enabled")
}

func (p sysconfigPolicy) PasswordMinLength(ctx context.Context) (int, error) {
	n, found, err := p.svc.LookupInt(ctx, "security.password_min_length")
	if err != nil {
		return 0, err
	}
	if !found {
		return security.MinPasswordLength, nil
	}
	return n, nil
}

func (p sysconfigPolicy) PasswordPolicy(ctx context.Context) (security.PasswordPolicy, error) {
	minLen, err := p.PasswordMinLength(ctx)
	if err != nil {
		return security.PasswordPolicy{}, err
	}
	lookupBool := func(key string) (bool, error) {
		val, found, lookupErr := p.svc.LookupBool(ctx, key)
		if lookupErr != nil {
			return false, lookupErr
		}
		if !found {
			return false, nil
		}
		return val, nil
	}
	reqUpper, err := lookupBool("security.password_require_uppercase")
	if err != nil {
		return security.PasswordPolicy{}, err
	}
	reqLower, err := lookupBool("security.password_require_lowercase")
	if err != nil {
		return security.PasswordPolicy{}, err
	}
	reqDigit, err := lookupBool("security.password_require_digit")
	if err != nil {
		return security.PasswordPolicy{}, err
	}
	reqSymbol, err := lookupBool("security.password_require_symbol")
	if err != nil {
		return security.PasswordPolicy{}, err
	}
	return security.PasswordPolicy{
		MinLength:        security.ClampPasswordMinLength(minLen),
		RequireUppercase: reqUpper,
		RequireLowercase: reqLower,
		RequireDigit:     reqDigit,
		RequireSymbol:    reqSymbol,
	}, nil
}

func (p sysconfigPolicy) AllowedEmailDomains(ctx context.Context) ([]string, error) {
	values, found, err := p.svc.LookupStringSlice(ctx, "security.allowed_email_domains")
	if err != nil {
		return nil, err
	}
	if !found || len(values) == 0 {
		return nil, nil
	}
	return values, nil
}

func (p sysconfigPolicy) LoginGuardPolicy(ctx context.Context) auth.LoginGuardPolicy {
	out := auth.LoginGuardPolicy{
		MaxAttempts: 5,
		BaseDelay:   30 * time.Second,
		MaxDelay:    15 * time.Minute,
	}
	if n, found, err := p.svc.LookupInt(ctx, "security.login_max_attempts"); err == nil && found && n >= 3 && n <= 20 {
		out.MaxAttempts = n
	} else if err != nil && p.log != nil {
		p.log.WarnContext(ctx, "failed to load security.login_max_attempts", slog.Any("error", err))
	}
	if sec, found, err := p.svc.LookupInt(ctx, "security.login_lock_base_seconds"); err == nil && found && sec >= 10 && sec <= 600 {
		out.BaseDelay = time.Duration(sec) * time.Second
	} else if err != nil && p.log != nil {
		p.log.WarnContext(ctx, "failed to load security.login_lock_base_seconds", slog.Any("error", err))
	}
	if sec, found, err := p.svc.LookupInt(ctx, "security.login_lock_max_seconds"); err == nil && found && sec >= 10 && sec <= 86400 {
		out.MaxDelay = time.Duration(sec) * time.Second
	} else if err != nil && p.log != nil {
		p.log.WarnContext(ctx, "failed to load security.login_lock_max_seconds", slog.Any("error", err))
	}
	if out.MaxDelay < out.BaseDelay {
		out.MaxDelay = out.BaseDelay
	}
	return out
}

func (p sysconfigPolicy) RefreshTokenTTL(ctx context.Context) time.Duration {
	fallback := 7 * 24 * time.Hour
	if p.cfg != nil && p.cfg.Auth.RefreshTokenTTL > 0 {
		fallback = p.cfg.Auth.RefreshTokenTTL
	}
	if hours, found, err := p.svc.LookupInt(ctx, "auth.refresh_token_ttl_hours"); err == nil && found && hours >= 1 && hours <= 720 {
		return time.Duration(hours) * time.Hour
	} else if err != nil && p.log != nil {
		p.log.WarnContext(ctx, "failed to load auth.refresh_token_ttl_hours", slog.Any("error", err))
	}
	return fallback
}

func (p sysconfigPolicy) SessionTTLDisplay(ctx context.Context) string {
	// Always derive the label from the effective refresh token TTL so display and enforcement never diverge.
	return formatSessionTTL(p.RefreshTokenTTL(ctx))
}

func (p sysconfigPolicy) StorageLimits(ctx context.Context) storage.DynamicLimits {
	limits := storage.DynamicLimits{
		MaxUploadBytes:   20 << 20,
		MaxAvatarBytes:   2 << 20,
		DefaultExportTTL: 7 * 24 * time.Hour,
	}
	if p.cfg != nil {
		if p.cfg.Storage.MaxUploadBytes > 0 {
			limits.MaxUploadBytes = p.cfg.Storage.MaxUploadBytes
		}
		if p.cfg.Storage.MaxAvatarBytes > 0 {
			limits.MaxAvatarBytes = p.cfg.Storage.MaxAvatarBytes
		}
		if p.cfg.Storage.DefaultExportTTL > 0 {
			limits.DefaultExportTTL = p.cfg.Storage.DefaultExportTTL
		}
	}
	if n, found, err := p.svc.LookupInt64(ctx, "storage.max_upload_bytes"); err == nil && found && n >= 1024 && n <= 1<<30 {
		limits.MaxUploadBytes = n
	} else if err != nil && p.log != nil {
		p.log.WarnContext(ctx, "failed to load storage.max_upload_bytes", slog.Any("error", err))
	}
	if n, found, err := p.svc.LookupInt64(ctx, "storage.max_avatar_bytes"); err == nil && found && n >= 1024 && n <= 1<<30 {
		limits.MaxAvatarBytes = n
	} else if err != nil && p.log != nil {
		p.log.WarnContext(ctx, "failed to load storage.max_avatar_bytes", slog.Any("error", err))
	}
	if limits.MaxAvatarBytes > limits.MaxUploadBytes {
		limits.MaxAvatarBytes = limits.MaxUploadBytes
	}
	if hours, found, err := p.svc.LookupInt(ctx, "storage.default_export_ttl_hours"); err == nil && found && hours >= 1 && hours <= 720 {
		limits.DefaultExportTTL = time.Duration(hours) * time.Hour
	} else if err != nil && p.log != nil {
		p.log.WarnContext(ctx, "failed to load storage.default_export_ttl_hours", slog.Any("error", err))
	}
	return limits
}

func (p sysconfigPolicy) TaskArtifactTTL(ctx context.Context) time.Duration {
	fallback := 24 * time.Hour
	if p.cfg != nil && p.cfg.Task.ArtifactTTL > 0 {
		fallback = p.cfg.Task.ArtifactTTL
	}
	if hours, found, err := p.svc.LookupInt(ctx, "task.artifact_ttl_hours"); err == nil && found && hours >= 1 && hours <= 720 {
		return time.Duration(hours) * time.Hour
	} else if err != nil && p.log != nil {
		p.log.WarnContext(ctx, "failed to load task.artifact_ttl_hours", slog.Any("error", err))
	}
	return fallback
}

func (p sysconfigPolicy) AuditLogRetention(ctx context.Context) time.Duration {
	if days, found, err := p.svc.LookupInt(ctx, "retention.audit_log_days"); err == nil && found && days >= 30 && days <= 3650 {
		return time.Duration(days) * 24 * time.Hour
	} else if err != nil && p.log != nil {
		p.log.WarnContext(ctx, "failed to load retention.audit_log_days", slog.Any("error", err))
	}
	return 90 * 24 * time.Hour
}

func (p sysconfigPolicy) NotificationRetention(ctx context.Context) time.Duration {
	if days, found, err := p.svc.LookupInt(ctx, "retention.notification_days"); err == nil && found && days >= 7 && days <= 365 {
		return time.Duration(days) * 24 * time.Hour
	} else if err != nil && p.log != nil {
		p.log.WarnContext(ctx, "failed to load retention.notification_days", slog.Any("error", err))
	}
	return notification.DefaultRetentionDays * 24 * time.Hour
}

func formatSessionTTL(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	if d%(24*time.Hour) == 0 {
		return strconv.FormatInt(int64(d/(24*time.Hour)), 10) + "d"
	}
	if d%time.Hour == 0 {
		return strconv.FormatInt(int64(d/time.Hour), 10) + "h"
	}
	if d >= time.Minute {
		return strconv.FormatInt(int64(d/time.Minute), 10) + "m"
	}
	return strconv.FormatInt(int64(d/time.Second), 10) + "s"
}
