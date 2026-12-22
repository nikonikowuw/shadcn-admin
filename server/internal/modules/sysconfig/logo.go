package sysconfig

import (
	"context"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/sysconfig/internal/sysconfigdb"
	"tianshu/server/internal/platform/apperr"
)

// UploadSiteLogo stores a validated branding image, atomically replaces site.logo_file_id,
// soft-deletes any genuinely superseded logo file, and invalidates the public config cache.
func (s *Service) UploadSiteLogo(ctx context.Context, actorID uuid.UUID, filename string, r io.Reader) (SiteLogoResponse, error) {
	if s.logo == nil {
		return SiteLogoResponse{}, apperr.New(http.StatusServiceUnavailable, apperr.CodeServiceUnavailable, "site logo storage is not configured")
	}

	newFileID, err := s.logo.UploadLogo(ctx, actorID, filename, r)
	if err != nil {
		return SiteLogoResponse{}, err
	}

	var prevFileID uuid.UUID
	txErr := s.repo.WithConfigLock(ctx, func(store Store) error {
		existing, getErr := store.GetConfigByKey(ctx, KeySiteLogoFileID)
		switch {
		case getErr == nil:
			if parsed, parseErr := uuid.Parse(strings.TrimSpace(existing.Value)); parseErr == nil {
				prevFileID = parsed
			}
			_, updateErr := store.UpdateConfig(ctx, &sysconfigdb.UpdateConfigParams{
				ID:          existing.ID,
				ConfigValue: newFileID.String(),
				ValueType:   ValueTypeString,
				GroupName:   existing.GroupName,
				Description: existing.Description,
				IsPublic:    false,
			})
			return updateErr
		case apperr.HasCode(getErr, apperr.CodeNotFound):
			id, idErr := uuid.NewV7()
			if idErr != nil {
				return apperr.Internal(idErr)
			}
			_, createErr := store.CreateConfig(ctx, &sysconfigdb.CreateConfigParams{
				ID:          id,
				ConfigKey:   KeySiteLogoFileID,
				ConfigValue: newFileID.String(),
				ValueType:   ValueTypeString,
				GroupName:   "general",
				Description: "Managed file ID for the custom site logo",
				IsPublic:    false,
				IsSystem:    true,
			})
			return createErr
		default:
			return getErr
		}
	})
	if txErr != nil {
		s.logo.SoftDeleteLogo(context.WithoutCancel(ctx), newFileID)
		return SiteLogoResponse{}, txErr
	}
	if prevFileID != uuid.Nil && prevFileID != newFileID {
		s.logo.SoftDeleteLogo(context.WithoutCancel(ctx), prevFileID)
	}
	s.invalidateCache()
	return SiteLogoResponse{LogoURL: SiteLogoPublicPath(newFileID)}, nil
}

// DeleteSiteLogo clears site.logo_file_id so clients fall back to the built-in default logo,
// soft-deletes the previously active logo file, and invalidates the public config cache.
func (s *Service) DeleteSiteLogo(ctx context.Context) (SiteLogoResponse, error) {
	var prevFileID uuid.UUID
	txErr := s.repo.WithConfigLock(ctx, func(store Store) error {
		existing, getErr := store.GetConfigByKey(ctx, KeySiteLogoFileID)
		if getErr != nil {
			if apperr.HasCode(getErr, apperr.CodeNotFound) {
				return nil
			}
			return getErr
		}
		if parsed, parseErr := uuid.Parse(strings.TrimSpace(existing.Value)); parseErr == nil {
			prevFileID = parsed
		}
		if strings.TrimSpace(existing.Value) == "" {
			return nil
		}
		_, updateErr := store.UpdateConfig(ctx, &sysconfigdb.UpdateConfigParams{
			ID:          existing.ID,
			ConfigValue: "",
			ValueType:   ValueTypeString,
			GroupName:   existing.GroupName,
			Description: existing.Description,
			IsPublic:    false,
		})
		return updateErr
	})
	if txErr != nil {
		return SiteLogoResponse{}, txErr
	}
	if prevFileID != uuid.Nil && s.logo != nil {
		s.logo.SoftDeleteLogo(context.WithoutCancel(ctx), prevFileID)
	}
	s.invalidateCache()
	return SiteLogoResponse{LogoURL: ""}, nil
}

func (s *Service) activeLogoFileID(ctx context.Context) (uuid.UUID, error) {
	if s.logo == nil {
		return uuid.Nil, errSiteLogoNotFound()
	}
	rawID, found, err := s.LookupString(ctx, KeySiteLogoFileID)
	if err != nil {
		return uuid.Nil, err
	}
	if !found {
		return uuid.Nil, errSiteLogoNotFound()
	}
	fileID, parseErr := uuid.Parse(strings.TrimSpace(rawID))
	if parseErr != nil || fileID == uuid.Nil {
		return uuid.Nil, errSiteLogoNotFound()
	}
	return fileID, nil
}

func mapLogoNotFound(err error) error {
	if apperr.HasCode(err, "FILE_NOT_FOUND") || apperr.HasCode(err, apperr.CodeNotFound) {
		return errSiteLogoNotFound()
	}
	return err
}

// GetSiteLogoMeta returns metadata for the currently configured custom site logo
// without opening its underlying object body.
func (s *Service) GetSiteLogoMeta(ctx context.Context) (SiteLogoMeta, error) {
	fileID, err := s.activeLogoFileID(ctx)
	if err != nil {
		return SiteLogoMeta{}, err
	}
	meta, err := s.logo.GetLogoMeta(ctx, fileID)
	if err != nil {
		return SiteLogoMeta{}, mapLogoNotFound(err)
	}
	return meta, nil
}

// OpenSiteLogoByID opens a specific site logo stream after metadata/ETag validation.
func (s *Service) OpenSiteLogoByID(ctx context.Context, fileID uuid.UUID) (SiteLogoStream, error) {
	if s.logo == nil || fileID == uuid.Nil {
		return SiteLogoStream{}, errSiteLogoNotFound()
	}
	stream, err := s.logo.OpenLogo(ctx, fileID)
	if err != nil {
		return SiteLogoStream{}, mapLogoNotFound(err)
	}
	return stream, nil
}

// OpenSiteLogo opens the currently configured custom site logo stream for public delivery.
func (s *Service) OpenSiteLogo(ctx context.Context) (SiteLogoStream, error) {
	fileID, err := s.activeLogoFileID(ctx)
	if err != nil {
		return SiteLogoStream{}, err
	}
	return s.OpenSiteLogoByID(ctx, fileID)
}
