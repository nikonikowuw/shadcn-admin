package storage

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"tianshu/server/internal/modules/storage/internal/storagedb"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/database"
	"tianshu/server/internal/platform/security"
	platformstorage "tianshu/server/internal/platform/storage"
)

const (
	defaultGCBatchSize   = 100
	softDeleteGraceDelay = 5 * time.Minute
)

// Store defines the narrow persistence contract required by Service.
type Store interface {
	Create(ctx context.Context, arg *storagedb.CreateStoredFileParams) (storagedb.StoredFile, error)
	GetByID(ctx context.Context, id uuid.UUID) (storagedb.StoredFile, error)
	List(ctx context.Context, filter *ListFilter) ([]storagedb.StoredFile, int64, error)
	SoftDelete(ctx context.Context, id uuid.UUID) (int64, error)
	BatchSoftDelete(ctx context.Context, ids []uuid.UUID, actorID uuid.UUID, canManage bool) (int64, error)
	ListForGC(ctx context.Context, driver string, deletedBefore, expiredBefore time.Time, limit int32) ([]storagedb.ListStoredFilesForGCRow, error)
	HardDelete(ctx context.Context, id uuid.UUID) (int64, error)
}

// PermissionChecker checks RBAC permissions for the acting user.
type PermissionChecker interface {
	HasPermission(ctx context.Context, userID uuid.UUID, code string) (bool, error)
}

// DynamicLimits supplies runtime storage limits and export TTL overrides.
type DynamicLimits struct {
	MaxUploadBytes   int64
	MaxAvatarBytes   int64
	DefaultExportTTL time.Duration
}

// Service coordinates validated file uploads, ownership/RBAC access control,
// authenticated streaming downloads, soft deletion, and background GC.
type Service struct {
	repo     Store
	backend  platformstorage.Store
	perms    PermissionChecker
	policies map[string]CategoryPolicy
	maxBytes int64
	limitsFn func(ctx context.Context) DynamicLimits
	log      *slog.Logger
}

// WithDynamicLimits attaches a runtime override reader for storage sizes and export TTL.
func (s *Service) WithDynamicLimits(fn func(ctx context.Context) DynamicLimits) *Service {
	s.limitsFn = fn
	return s
}

func (s *Service) effectivePolicy(ctx context.Context, category string) (CategoryPolicy, bool) {
	cat := normalizeCategory(category)
	p, ok := s.policies[cat]
	if !ok {
		return CategoryPolicy{}, false
	}
	if s.limitsFn == nil {
		return p, true
	}
	dyn := s.limitsFn(ctx)
	if cat == CategoryAvatar || cat == CategoryBranding {
		if dyn.MaxAvatarBytes > 0 {
			p.MaxBytes = dyn.MaxAvatarBytes
		}
	} else if dyn.MaxUploadBytes > 0 {
		p.MaxBytes = dyn.MaxUploadBytes
	}
	if cat == CategoryExport && dyn.DefaultExportTTL > 0 {
		p.DefaultTTL = dyn.DefaultExportTTL
	}
	return p, true
}

// NewService constructs a storage Service.
func NewService(
	repo Store,
	backend platformstorage.Store,
	perms PermissionChecker,
	cfg *config.StorageConfig,
	log *slog.Logger,
) *Service {
	if log == nil {
		log = slog.Default()
	}
	policies := BuildPolicies(cfg)
	var maxBytes int64
	for _, p := range policies {
		if p.MaxBytes > maxBytes {
			maxBytes = p.MaxBytes
		}
	}
	return &Service{
		repo:     repo,
		backend:  backend,
		perms:    perms,
		policies: policies,
		maxBytes: maxBytes,
		log:      log,
	}
}

// MaxUploadBytesContext returns the highest byte limit across all configured categories using ctx.
func (s *Service) MaxUploadBytesContext(ctx context.Context) int64 {
	if s.limitsFn == nil {
		return s.maxBytes
	}
	dyn := s.limitsFn(ctx)
	maxBytes := max(dyn.MaxUploadBytes, dyn.MaxAvatarBytes)
	if maxBytes > 0 {
		return maxBytes
	}
	return s.maxBytes
}

// PolicyForContext returns the upload validation policy for category using ctx.
func (s *Service) PolicyForContext(ctx context.Context, category string) (CategoryPolicy, bool) {
	return s.effectivePolicy(ctx, category)
}

// Upload validates category size and MIME policies, structurally checks OOXML packages,
// persists bytes atomically via the configured storage driver, and stores metadata in PostgreSQL.
func (s *Service) Upload(ctx context.Context, params *UploadParams, r io.Reader) (FileDTO, error) {
	category := normalizeCategory(params.Category)
	if category == "" {
		category = CategoryAttachment
	}
	policy, ok := s.effectivePolicy(ctx, category)
	if !ok {
		return FileDTO{}, errFileInvalidCategory()
	}

	sniff, bodyReader, err := platformstorage.SniffAndValidate(r, params.OriginalName, platformstorage.ValidationPolicy{
		AllowedMIMEs: policy.AllowedMIMEs,
	})
	if err != nil {
		switch {
		case errors.Is(err, platformstorage.ErrEmptyFile):
			return FileDTO{}, errFileEmpty()
		case errors.Is(err, platformstorage.ErrInvalidMIME):
			return FileDTO{}, errFileInvalidType(extractDetectedMIME(err))
		default:
			return FileDTO{}, apperr.Internal(err)
		}
	}

	fileID, err := security.NewID()
	if err != nil {
		return FileDTO{}, apperr.Internal(err)
	}
	key, err := platformstorage.BuildKey(category, fileID)
	if err != nil {
		return FileDTO{}, apperr.Internal(err)
	}

	putRes, err := s.backend.Put(ctx, key, bodyReader, platformstorage.PutOptions{
		ContentType: sniff.MIMEType,
		MaxBytes:    policy.MaxBytes,
		Metadata: map[string]string{
			"category": category,
		},
	})
	if err != nil {
		if errors.Is(err, platformstorage.ErrTooLarge) {
			return FileDTO{}, errFileTooLarge()
		}
		return FileDTO{}, apperr.Internal(err)
	}

	if platformstorage.IsOOXMLMIME(sniff.MIMEType) {
		object, openErr := s.backend.Open(ctx, putRes.Key)
		if openErr != nil {
			s.cleanupObject(ctx, putRes.Key, "failed to clean up object after OOXML open error")
			return FileDTO{}, apperr.Internal(openErr)
		}
		validationErr := platformstorage.ValidateOOXML(object, putRes.Size, sniff.MIMEType)
		closeErr := object.Close()
		if validationErr != nil {
			s.cleanupObject(ctx, putRes.Key, "failed to clean up invalid OOXML object")
			if errors.Is(validationErr, platformstorage.ErrInvalidOOXML) {
				return FileDTO{}, errFileInvalidType("application/zip")
			}
			return FileDTO{}, apperr.Internal(validationErr)
		}
		if closeErr != nil {
			s.cleanupObject(ctx, putRes.Key, "failed to clean up object after OOXML close error")
			return FileDTO{}, apperr.Internal(closeErr)
		}
	}

	var expiresAt *time.Time
	if params.ExpiresAt != nil {
		t := params.ExpiresAt.UTC()
		expiresAt = &t
	} else if policy.DefaultTTL > 0 {
		t := time.Now().UTC().Add(policy.DefaultTTL)
		expiresAt = &t
	}

	row, err := s.repo.Create(ctx, &storagedb.CreateStoredFileParams{
		ID:            fileID,
		StorageDriver: s.backend.Driver(),
		StorageKey:    putRes.Key,
		Category:      category,
		OriginalName:  sniff.OriginalName,
		Ext:           sniff.Ext,
		MimeType:      sniff.MIMEType,
		SizeBytes:     putRes.Size,
		Sha256:        putRes.SHA256,
		Visibility:    policy.DefaultVisibility,
		BizType:       truncateField(strings.TrimSpace(params.BizType), 64),
		BizID:         truncateField(strings.TrimSpace(params.BizID), 128),
		UploadedBy:    params.UploadedBy,
		ExpiresAt:     expiresAt,
	})
	if err != nil {
		if metadataInsertRejected(err) {
			s.cleanupObject(ctx, putRes.Key, "failed to clean up orphaned object after rejected metadata insert")
		} else {
			// 提交结果不明确时保留对象，避免删除已提交记录引用的文件。
			s.log.WarnContext(ctx, "retaining file after uncertain metadata insert",
				slog.String("file_id", fileID.String()),
				slog.String("storage_key", putRes.Key),
				slog.Any("error", err),
			)
		}
		return FileDTO{}, err
	}

	return toFileDTO(&row, time.Now().UTC()), nil
}

// metadataInsertRejected 只识别未发送请求或 PostgreSQL 明确拒绝数据的错误。
func metadataInsertRejected(err error) bool {
	if pgconn.SafeToRetry(err) {
		return true
	}
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (strings.HasPrefix(pgErr.Code, "22") || strings.HasPrefix(pgErr.Code, "23"))
}

func (s *Service) cleanupObject(ctx context.Context, key, message string) {
	if err := s.backend.Delete(context.WithoutCancel(ctx), key); err != nil {
		s.log.WarnContext(ctx, message,
			slog.String("storage_key", key),
			slog.Any("error", err),
		)
	}
}

// Get returns metadata for fileID after enforcing visibility/ownership/RBAC checks.
func (s *Service) Get(ctx context.Context, actorID, fileID uuid.UUID) (FileDTO, error) {
	row, err := s.getActiveRow(ctx, fileID)
	if err != nil {
		return FileDTO{}, err
	}
	if err := s.authorizeRead(ctx, actorID, &row, PermReadAll); err != nil {
		return FileDTO{}, err
	}
	return toFileDTO(&row, time.Now().UTC()), nil
}

// List returns paginated file metadata scoped to the caller's files by default,
// or all files when scope="all" and the caller holds file:read_all.
func (s *Service) List(ctx context.Context, actorID uuid.UUID, query *ListQuery) (ListResponse, error) {
	scope := strings.ToLower(strings.TrimSpace(query.Scope))
	if scope == "" {
		scope = "mine"
	}

	var ownerID *uuid.UUID
	if scope == "all" {
		allowed, err := s.hasPerm(ctx, actorID, PermReadAll)
		if err != nil {
			return ListResponse{}, err
		}
		if !allowed {
			return ListResponse{}, errFileForbidden()
		}
	} else {
		id := actorID
		ownerID = &id
	}

	page, pageSize, _ := database.NormalizePagination(query.Page, query.PageSize)
	rows, total, err := s.repo.List(ctx, &ListFilter{
		OwnerID:   ownerID,
		Category:  normalizeCategory(query.Category),
		Search:    query.Search,
		Page:      page,
		PageSize:  pageSize,
		SortBy:    query.SortBy,
		SortOrder: query.SortOrder,
	})
	if err != nil {
		return ListResponse{}, err
	}

	now := time.Now().UTC()
	items := make([]FileDTO, len(rows))
	for i := range rows {
		items[i] = toFileDTO(&rows[i], now)
	}

	return ListResponse{
		Items: items,
		Pagination: PaginationMeta{
			Total:    total,
			Page:     page,
			PageSize: pageSize,
		},
	}, nil
}

// OpenForDownload authorizes access, rejects expired files, and returns a stream.
// Inline rendering is enabled only for safe raster image MIME types (never SVG/HTML).
func (s *Service) OpenForDownload(ctx context.Context, actorID, fileID uuid.UUID, wantInline bool) (DownloadResult, error) {
	row, err := s.getActiveRow(ctx, fileID)
	if err != nil {
		return DownloadResult{}, err
	}
	if authErr := s.authorizeRead(ctx, actorID, &row, PermDownloadAll); authErr != nil {
		return DownloadResult{}, authErr
	}

	now := time.Now().UTC()
	if row.ExpiresAt != nil && !row.ExpiresAt.After(now) {
		return DownloadResult{}, errFileExpired()
	}

	rc, err := s.backend.Open(ctx, row.StorageKey)
	if err != nil {
		if errors.Is(err, platformstorage.ErrNotFound) {
			return DownloadResult{}, errFileNotFound()
		}
		return DownloadResult{}, apperr.Internal(err)
	}

	safeInline := wantInline && platformstorage.IsSafeInlineImage(row.MimeType)
	return DownloadResult{
		File:   toFileDTO(&row, now),
		Reader: rc,
		Inline: safeInline,
	}, nil
}

func (s *Service) getBrandingRow(ctx context.Context, fileID uuid.UUID) (storagedb.StoredFile, time.Time, error) {
	row, err := s.getActiveRow(ctx, fileID)
	if err != nil {
		return storagedb.StoredFile{}, time.Time{}, err
	}
	if row.Category != CategoryBranding || !platformstorage.IsSafeInlineImage(row.MimeType) {
		return storagedb.StoredFile{}, time.Time{}, errFileNotFound()
	}

	now := time.Now().UTC()
	if row.ExpiresAt != nil && !row.ExpiresAt.After(now) {
		return storagedb.StoredFile{}, time.Time{}, errFileExpired()
	}
	return row, now, nil
}

// GetBrandingAssetMeta returns metadata for a system-managed branding image without opening
// the underlying object stream, enabling cheap conditional 304 checks.
func (s *Service) GetBrandingAssetMeta(ctx context.Context, fileID uuid.UUID) (FileDTO, error) {
	row, now, err := s.getBrandingRow(ctx, fileID)
	if err != nil {
		return FileDTO{}, err
	}
	return toFileDTO(&row, now), nil
}

// OpenBrandingAsset opens a system-managed branding image stream without requiring
// caller authentication. It strictly enforces CategoryBranding and safe raster MIME
// types so private or non-image files can never be exposed through public branding endpoints.
func (s *Service) OpenBrandingAsset(ctx context.Context, fileID uuid.UUID) (DownloadResult, error) {
	row, now, err := s.getBrandingRow(ctx, fileID)
	if err != nil {
		return DownloadResult{}, err
	}

	rc, err := s.backend.Open(ctx, row.StorageKey)
	if err != nil {
		if errors.Is(err, platformstorage.ErrNotFound) {
			return DownloadResult{}, errFileNotFound()
		}
		return DownloadResult{}, apperr.Internal(err)
	}

	return DownloadResult{
		File:   toFileDTO(&row, now),
		Reader: rc,
		Inline: true,
	}, nil
}

// Delete soft-deletes fileID if the caller owns it or holds file:manage.
func (s *Service) Delete(ctx context.Context, actorID, fileID uuid.UUID) error {
	row, err := s.getActiveRow(ctx, fileID)
	if err != nil {
		return err
	}
	if !isOwner(actorID, &row) {
		allowed, permErr := s.hasPerm(ctx, actorID, PermManage)
		if permErr != nil {
			return permErr
		}
		if !allowed {
			return errFileForbidden()
		}
	}

	n, err := s.repo.SoftDelete(ctx, fileID)
	if err != nil {
		return err
	}
	if n == 0 {
		return errFileNotFound()
	}
	return nil
}

// BatchDelete atomically soft-deletes multiple non-avatar files authorized for actorID.
// Owners can delete their own files; callers holding file:manage can delete across owners.
func (s *Service) BatchDelete(ctx context.Context, actorID uuid.UUID, req *BatchDeleteRequest) (BatchResultResponse, error) {
	canManage, err := s.hasPerm(ctx, actorID, PermManage)
	if err != nil {
		return BatchResultResponse{}, err
	}
	affected, err := s.repo.BatchSoftDelete(ctx, req.IDs, actorID, canManage)
	if err != nil {
		return BatchResultResponse{}, err
	}
	return BatchResultResponse{Affected: affected}, nil
}

// SoftDeleteByIDBestEffort soft-deletes a system-managed file (such as a replaced avatar)
// without ownership lookup; callers are responsible for verifying ownership first.
func (s *Service) SoftDeleteByIDBestEffort(ctx context.Context, fileID uuid.UUID) {
	if fileID == uuid.Nil {
		return
	}
	if _, err := s.repo.SoftDelete(ctx, fileID); err != nil {
		s.log.WarnContext(ctx, "failed to soft delete superseded file",
			slog.String("file_id", fileID.String()),
			slog.Any("error", err),
		)
	}
}

// CleanupWorker periodically removes soft-deleted (past grace period) and expired
// stored files from disk and PostgreSQL.
func (s *Service) CleanupWorker(interval time.Duration) func(ctx context.Context) {
	if interval <= 0 {
		interval = time.Hour
	}
	return func(ctx context.Context) {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.runGC(ctx)
			}
		}
	}
}

func (s *Service) runGC(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		now := time.Now().UTC()
		candidates, err := s.repo.ListForGC(ctx, s.backend.Driver(), now.Add(-softDeleteGraceDelay), now, defaultGCBatchSize)
		if err != nil {
			s.log.WarnContext(ctx, "storage gc query failed", slog.Any("error", err))
			return
		}
		if len(candidates) == 0 {
			return
		}

		progress := false
		for _, c := range candidates {
			if ctx.Err() != nil {
				return
			}
			if c.StorageDriver != s.backend.Driver() {
				continue
			}
			if err := s.backend.Delete(ctx, c.StorageKey); err != nil {
				s.log.WarnContext(ctx, "storage gc failed to delete object",
					slog.String("file_id", c.ID.String()),
					slog.String("storage_key", c.StorageKey),
					slog.Any("error", err),
				)
				continue
			}
			if _, err := s.repo.HardDelete(ctx, c.ID); err != nil {
				s.log.WarnContext(ctx, "storage gc failed to delete metadata row",
					slog.String("file_id", c.ID.String()),
					slog.Any("error", err),
				)
				continue
			}
			progress = true
		}
		if !progress || len(candidates) < defaultGCBatchSize {
			return
		}
	}
}

func (s *Service) getActiveRow(ctx context.Context, fileID uuid.UUID) (storagedb.StoredFile, error) {
	row, err := s.repo.GetByID(ctx, fileID)
	if err != nil {
		var appErr *apperr.AppError
		if errors.As(err, &appErr) && appErr.Code == apperr.CodeNotFound {
			return storagedb.StoredFile{}, errFileNotFound()
		}
		return storagedb.StoredFile{}, err
	}
	return row, nil
}

func (s *Service) authorizeRead(ctx context.Context, actorID uuid.UUID, row *storagedb.StoredFile, adminPerm string) error {
	if row.Visibility == VisibilityAuthenticated {
		return nil
	}
	if isOwner(actorID, row) {
		return nil
	}
	allowed, err := s.hasPerm(ctx, actorID, adminPerm)
	if err != nil {
		return err
	}
	if !allowed {
		return errFileForbidden()
	}
	return nil
}

func (s *Service) hasPerm(ctx context.Context, actorID uuid.UUID, code string) (bool, error) {
	if s.perms == nil {
		return false, nil
	}
	return s.perms.HasPermission(ctx, actorID, code)
}

func isOwner(actorID uuid.UUID, row *storagedb.StoredFile) bool {
	return row.UploadedBy != nil && *row.UploadedBy == actorID
}

func extractDetectedMIME(err error) string {
	const marker = "detected "
	msg := err.Error()
	idx := strings.Index(msg, marker)
	if idx < 0 {
		return ""
	}
	return strings.TrimSpace(msg[idx+len(marker):])
}

func truncateField(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	for len(s) > maxBytes {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}
