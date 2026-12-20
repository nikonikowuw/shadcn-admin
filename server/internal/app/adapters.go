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

// brandingLogoAdapter bridges sysconfig's narrow LogoManager contract to the storage module.
type brandingLogoAdapter struct {
	svc *storage.Service
}

func (a brandingLogoAdapter) UploadLogo(ctx context.Context, actorID uuid.UUID, filename string, r io.Reader) (uuid.UUID, error) {
	var ownerID *uuid.UUID
	if actorID != uuid.Nil {
		id := actorID
		ownerID = &id
	}
	dto, err := a.svc.Upload(ctx, &storage.UploadParams{
		Category:     storage.CategoryBranding,
		OriginalName: filename,
		BizType:      "site_logo",
		BizID:        "default",
		UploadedBy:   ownerID,
	}, r)
	if err != nil {
		return uuid.Nil, err
	}
	return dto.ID, nil
}

func (a brandingLogoAdapter) GetLogoMeta(ctx context.Context, fileID uuid.UUID) (sysconfig.SiteLogoMeta, error) {
	file, err := a.svc.GetBrandingAssetMeta(ctx, fileID)
	if err != nil {
		return sysconfig.SiteLogoMeta{}, err
	}
	return sysconfig.SiteLogoMeta{
		FileID:       file.ID,
		OriginalName: file.OriginalName,
		MIMEType:     file.MIMEType,
		SizeBytes:    file.SizeBytes,
		SHA256:       file.SHA256,
	}, nil
}

func (a brandingLogoAdapter) OpenLogo(ctx context.Context, fileID uuid.UUID) (sysconfig.SiteLogoStream, error) {
	dl, err := a.svc.OpenBrandingAsset(ctx, fileID)
	if err != nil {
		return sysconfig.SiteLogoStream{}, err
	}
	return sysconfig.SiteLogoStream{
		FileID:       dl.File.ID,
		OriginalName: dl.File.OriginalName,
		MIMEType:     dl.File.MIMEType,
		SizeBytes:    dl.File.SizeBytes,
		SHA256:       dl.File.SHA256,
		Reader:       dl.Reader,
	}, nil
}

func (a brandingLogoAdapter) MaxLogoBytes(ctx context.Context) int64 {
	if pol, ok := a.svc.PolicyForContext(ctx, storage.CategoryBranding); ok {
		return pol.MaxBytes
	}
	return 2 << 20
}

func (a brandingLogoAdapter) SoftDeleteLogo(ctx context.Context, fileID uuid.UUID) {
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

func (p sysconfigPolicy) lookupPolicyInt(ctx context.Context, key string, fallback int) int {
	minVal, maxVal, ok := sysconfig.PolicyIntRange(key)
	if !ok {
		return fallback
	}
	n, found, err := p.svc.LookupInt(ctx, key)
	if err != nil {
		if p.log != nil {
			p.log.WarnContext(ctx, "failed to load "+key, slog.Any("error", err))
		}
		return fallback
	}
	if found && int64(n) >= minVal && int64(n) <= maxVal {
		return n
	}
	return fallback
}

func (p sysconfigPolicy) lookupPolicyInt64(ctx context.Context, key string, fallback int64) int64 {
	minVal, maxVal, ok := sysconfig.PolicyIntRange(key)
	if !ok {
		return fallback
	}
	n, found, err := p.svc.LookupInt64(ctx, key)
	if err != nil {
		if p.log != nil {
			p.log.WarnContext(ctx, "failed to load "+key, slog.Any("error", err))
		}
		return fallback
	}
	if found && n >= minVal && n <= maxVal {
		return n
	}
	return fallback
}

func (p sysconfigPolicy) LoginGuardPolicy(ctx context.Context) auth.LoginGuardPolicy {
	out := auth.LoginGuardPolicy{
		MaxAttempts: p.lookupPolicyInt(ctx, "security.login_max_attempts", 5),
		BaseDelay:   time.Duration(p.lookupPolicyInt(ctx, "security.login_lock_base_seconds", 30)) * time.Second,
		MaxDelay:    time.Duration(p.lookupPolicyInt(ctx, "security.login_lock_max_seconds", 900)) * time.Second,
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
	if hours := p.lookupPolicyInt(ctx, "auth.refresh_token_ttl_hours", 0); hours > 0 {
		return time.Duration(hours) * time.Hour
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
	limits.MaxUploadBytes = p.lookupPolicyInt64(ctx, "storage.max_upload_bytes", limits.MaxUploadBytes)
	limits.MaxAvatarBytes = p.lookupPolicyInt64(ctx, "storage.max_avatar_bytes", limits.MaxAvatarBytes)
	if limits.MaxAvatarBytes > limits.MaxUploadBytes {
		limits.MaxAvatarBytes = limits.MaxUploadBytes
	}
	if hours := p.lookupPolicyInt(ctx, "storage.default_export_ttl_hours", 0); hours > 0 {
		limits.DefaultExportTTL = time.Duration(hours) * time.Hour
	}
	return limits
}

func (p sysconfigPolicy) TaskArtifactTTL(ctx context.Context) time.Duration {
	fallback := 24 * time.Hour
	if p.cfg != nil && p.cfg.Task.ArtifactTTL > 0 {
		fallback = p.cfg.Task.ArtifactTTL
	}
	if hours := p.lookupPolicyInt(ctx, "task.artifact_ttl_hours", 0); hours > 0 {
		return time.Duration(hours) * time.Hour
	}
	return fallback
}

func (p sysconfigPolicy) AuditLogRetention(ctx context.Context) time.Duration {
	days := p.lookupPolicyInt(ctx, "retention.audit_log_days", 90)
	return time.Duration(days) * 24 * time.Hour
}

func (p sysconfigPolicy) NotificationRetention(ctx context.Context) time.Duration {
	days := p.lookupPolicyInt(ctx, "retention.notification_days", notification.DefaultRetentionDays)
	return time.Duration(days) * 24 * time.Hour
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
