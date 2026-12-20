package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/asynctask"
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

func (a avatarStorageAdapter) MaxAvatarBytes() int64 {
	if pol, ok := a.svc.PolicyFor(storage.CategoryAvatar); ok {
		return pol.MaxBytes
	}
	return 2 << 20
}

func (a avatarStorageAdapter) SoftDeleteAvatar(ctx context.Context, fileID uuid.UUID) {
	a.svc.SoftDeleteByIDBestEffort(ctx, fileID)
}

// sysconfigPolicy adapts runtime sysconfig entries to auth and user policy readers.
type sysconfigPolicy struct {
	svc *sysconfig.Service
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

func (p sysconfigPolicy) SessionTTLDisplay(ctx context.Context) string {
	val, found, err := p.svc.LookupString(ctx, "security.session_ttl_display")
	if err != nil {
		if p.log != nil {
			p.log.WarnContext(ctx, "failed to load security.session_ttl_display", slog.Any("error", err))
		}
		return ""
	}
	if !found {
		return ""
	}
	return val
}
