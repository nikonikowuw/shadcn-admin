package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"tianshu/server/internal/modules/storage/internal/storagedb"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/config"
	platformstorage "tianshu/server/internal/platform/storage"
)

type stubStore struct {
	mu      sync.Mutex
	rows    map[uuid.UUID]storagedb.StoredFile
	failPut error
}

func newStubStore() *stubStore {
	return &stubStore{rows: make(map[uuid.UUID]storagedb.StoredFile)}
}

func (s *stubStore) Create(_ context.Context, arg *storagedb.CreateStoredFileParams) (storagedb.StoredFile, error) {
	if s.failPut != nil {
		return storagedb.StoredFile{}, s.failPut
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	row := storagedb.StoredFile{
		ID:            arg.ID,
		StorageDriver: arg.StorageDriver,
		StorageKey:    arg.StorageKey,
		Category:      arg.Category,
		OriginalName:  arg.OriginalName,
		Ext:           arg.Ext,
		MimeType:      arg.MimeType,
		SizeBytes:     arg.SizeBytes,
		Sha256:        arg.Sha256,
		Visibility:    arg.Visibility,
		BizType:       arg.BizType,
		BizID:         arg.BizID,
		UploadedBy:    arg.UploadedBy,
		ExpiresAt:     arg.ExpiresAt,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	s.rows[row.ID] = row
	return row, nil
}

func (s *stubStore) GetByID(_ context.Context, id uuid.UUID) (storagedb.StoredFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.rows[id]
	if !ok || row.DeletedAt != nil {
		return storagedb.StoredFile{}, apperr.NotFound(apperr.CodeNotFound, "not found")
	}
	return row, nil
}

func (s *stubStore) List(_ context.Context, filter *ListFilter) ([]storagedb.StoredFile, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []storagedb.StoredFile
	for _, r := range s.rows {
		if r.DeletedAt != nil {
			continue
		}
		if filter.OwnerID != nil && (r.UploadedBy == nil || *r.UploadedBy != *filter.OwnerID) {
			continue
		}
		if filter.Category != "" && r.Category != filter.Category {
			continue
		}
		out = append(out, r)
	}
	return out, int64(len(out)), nil
}

func (s *stubStore) SoftDelete(_ context.Context, id uuid.UUID) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.rows[id]
	if !ok || row.DeletedAt != nil {
		return 0, nil
	}
	now := time.Now().UTC()
	row.DeletedAt = &now
	s.rows[id] = row
	return 1, nil
}

func (s *stubStore) BatchSoftDelete(_ context.Context, ids []uuid.UUID, actorID uuid.UUID, canManage bool) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := make(map[uuid.UUID]struct{}, len(ids))
	var affected int64
	now := time.Now().UTC()
	for _, id := range ids {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		row, ok := s.rows[id]
		if !ok || row.DeletedAt != nil || row.Category == CategoryAvatar || row.Category == CategoryBranding {
			continue
		}
		if !canManage && (row.UploadedBy == nil || *row.UploadedBy != actorID) {
			continue
		}
		row.DeletedAt = &now
		s.rows[id] = row
		affected++
	}
	return affected, nil
}

func (s *stubStore) ListForGC(_ context.Context, driver string, deletedBefore, expiredBefore time.Time, limit int32) ([]storagedb.ListStoredFilesForGCRow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []storagedb.ListStoredFilesForGCRow
	for _, r := range s.rows {
		if r.StorageDriver != driver {
			continue
		}
		if (r.DeletedAt != nil && !r.DeletedAt.After(deletedBefore)) ||
			(r.ExpiresAt != nil && !r.ExpiresAt.After(expiredBefore)) {
			out = append(out, storagedb.ListStoredFilesForGCRow{
				ID:            r.ID,
				StorageDriver: r.StorageDriver,
				StorageKey:    r.StorageKey,
			})
			if limit > 0 && int32(len(out)) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (s *stubStore) HardDelete(_ context.Context, id uuid.UUID) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.rows[id]; !ok {
		return 0, nil
	}
	delete(s.rows, id)
	return 1, nil
}

type stubPerms struct {
	allow map[string]bool
}

func (p stubPerms) HasPermission(_ context.Context, _ uuid.UUID, code string) (bool, error) {
	return p.allow[code], nil
}

func newTestService(t *testing.T, perms PermissionChecker) (*Service, *stubStore, *platformstorage.LocalDiskStore, string) {
	t.Helper()
	rootDir := t.TempDir()
	backend, err := platformstorage.NewLocalDiskStore(rootDir)
	if err != nil {
		t.Fatalf("NewLocalDiskStore: %v", err)
	}
	repo := newStubStore()
	cfg := config.StorageConfig{
		Driver:           "local",
		LocalDir:         rootDir,
		MaxUploadBytes:   4096,
		MaxAvatarBytes:   1024,
		DefaultExportTTL: time.Hour,
	}
	return NewService(repo, backend, perms, &cfg, nil), repo, backend, rootDir
}

func countFilesOnDisk(t *testing.T, root string) int {
	t.Helper()
	count := 0
	if err := filepath.WalkDir(root, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			count++
		}
		return nil
	}); err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return count
}

type commitThenFailStore struct {
	*stubStore
}

func (s commitThenFailStore) Create(ctx context.Context, arg *storagedb.CreateStoredFileParams) (storagedb.StoredFile, error) {
	if _, err := s.stubStore.Create(ctx, arg); err != nil {
		return storagedb.StoredFile{}, err
	}
	return storagedb.StoredFile{}, apperr.Internal(io.ErrUnexpectedEOF)
}

func TestUploadPreservesObjectWhenCommitOutcomeIsUnknown(t *testing.T) {
	svc, repo, _, _ := newTestService(t, stubPerms{})
	svc.repo = commitThenFailStore{repo}
	ctx := t.Context()
	owner := uuid.New()
	payload := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	if _, err := svc.Upload(ctx, &UploadParams{OriginalName: "committed.png", UploadedBy: &owner}, bytes.NewReader(payload)); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected original metadata error, got %v", err)
	}
	rows, _, err := repo.List(ctx, &ListFilter{OwnerID: &owner})
	if err != nil || len(rows) != 1 {
		t.Fatalf("expected one committed file record, got %d, err=%v", len(rows), err)
	}
	dl, err := svc.OpenForDownload(ctx, owner, rows[0].ID, false)
	if err != nil {
		t.Fatalf("committed file lost its object: %v", err)
	}
	got, err := io.ReadAll(dl.Reader)
	if closeErr := dl.Reader.Close(); closeErr != nil {
		t.Fatalf("close retained object: %v", closeErr)
	}
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("retained bytes = %x, err=%v", got, err)
	}
}

func TestServiceUploadAuthAndDownloadPolicies(t *testing.T) {
	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	owner := uuid.New()
	other := uuid.New()

	svc, repo, backend, rootDir := newTestService(t, stubPerms{allow: map[string]bool{}})

	// 1. Private attachment upload + ownership enforcement.
	att, err := svc.Upload(context.Background(), &UploadParams{
		Category:     CategoryAttachment,
		OriginalName: "secret.png",
		UploadedBy:   &owner,
	}, bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("Upload attachment: %v", err)
	}
	if att.Visibility != VisibilityPrivate {
		t.Fatalf("expected private visibility, got %q", att.Visibility)
	}

	if _, getErr := svc.Get(context.Background(), other, att.ID); getErr == nil {
		t.Fatal("expected forbidden for non-owner reading private attachment")
	}
	if _, dlErr := svc.OpenForDownload(context.Background(), other, att.ID, true); dlErr == nil {
		t.Fatal("expected forbidden for non-owner downloading private attachment")
	}

	dl, err := svc.OpenForDownload(context.Background(), owner, att.ID, true)
	if err != nil {
		t.Fatalf("owner OpenForDownload: %v", err)
	}
	_ = dl.Reader.Close()
	if !dl.Inline {
		t.Fatal("expected safe raster image inline=true")
	}

	// 2. CSV must never render inline even when requested.
	csvDTO, err := svc.Upload(context.Background(), &UploadParams{
		Category:     CategoryImport,
		OriginalName: "users.csv",
		UploadedBy:   &owner,
	}, bytes.NewReader([]byte("email,name\na@b.com,Alice\n")))
	if err != nil {
		t.Fatalf("Upload csv: %v", err)
	}
	csvDL, err := svc.OpenForDownload(context.Background(), owner, csvDTO.ID, true)
	if err != nil {
		t.Fatalf("OpenForDownload csv: %v", err)
	}
	_ = csvDL.Reader.Close()
	if csvDL.Inline {
		t.Fatal("CSV must force attachment disposition, never inline")
	}

	// 3. Authenticated avatar is readable by other logged-in users.
	avatar, err := svc.Upload(context.Background(), &UploadParams{
		Category:     CategoryAvatar,
		OriginalName: "me.png",
		UploadedBy:   &owner,
	}, bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("Upload avatar: %v", err)
	}
	if avatar.Visibility != VisibilityAuthenticated {
		t.Fatalf("expected authenticated visibility for avatar, got %q", avatar.Visibility)
	}
	avatarDL, err := svc.OpenForDownload(context.Background(), other, avatar.ID, true)
	if err != nil {
		t.Fatalf("other user OpenForDownload avatar: %v", err)
	}
	data, _ := io.ReadAll(avatarDL.Reader)
	_ = avatarDL.Reader.Close()
	if !bytes.Equal(data, pngBytes) {
		t.Fatal("downloaded avatar bytes mismatch")
	}

	// 4. Reject SVG avatar upload (XSS mitigation).
	_, err = svc.Upload(context.Background(), &UploadParams{
		Category:     CategoryAvatar,
		OriginalName: "xss.svg",
		UploadedBy:   &owner,
	}, bytes.NewReader([]byte(`<svg onload="alert(1)"></svg>`)))
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Code != CodeFileInvalidType {
		t.Fatalf("expected FILE_INVALID_TYPE for svg, got %v", err)
	}

	// 5. Reject oversized avatar (> 1024 bytes).
	bigPNG := append(append([]byte{}, pngBytes...), make([]byte, 1200)...)
	_, err = svc.Upload(context.Background(), &UploadParams{
		Category:     CategoryAvatar,
		OriginalName: "big.png",
		UploadedBy:   &owner,
	}, bytes.NewReader(bigPNG))
	if !errors.As(err, &appErr) || appErr.Code != CodeFileTooLarge {
		t.Fatalf("expected FILE_TOO_LARGE, got %v", err)
	}

	// 6. PostgreSQL 明确拒绝元数据写入时立即清理对象。
	filesBefore := countFilesOnDisk(t, rootDir)
	repo.failPut = apperr.Conflict(apperr.CodeConflict, "constraint violation").WithCause(&pgconn.PgError{Code: "23503"})
	_, err = svc.Upload(context.Background(), &UploadParams{
		Category:     CategoryAttachment,
		OriginalName: "orphan.png",
		UploadedBy:   &owner,
	}, bytes.NewReader(pngBytes))
	if err == nil {
		t.Fatal("expected db error")
	}
	repo.failPut = nil
	if filesAfter := countFilesOnDisk(t, rootDir); filesAfter != filesBefore {
		t.Fatalf("expected physical object rollback on DB error: before=%d after=%d", filesBefore, filesAfter)
	}

	// 7. Non-owner cannot delete; owner can soft-delete; GC hard-deletes expired rows.
	if delErr := svc.Delete(context.Background(), other, att.ID); delErr == nil {
		t.Fatal("expected forbidden deleting another user's file")
	}
	if err = svc.Delete(context.Background(), owner, att.ID); err != nil {
		t.Fatalf("owner Delete: %v", err)
	}
	if _, getErr := svc.Get(context.Background(), owner, att.ID); getErr == nil {
		t.Fatal("expected not found after soft delete")
	}

	expiredTime := time.Now().UTC().Add(-time.Minute)
	expDTO, err := svc.Upload(context.Background(), &UploadParams{
		Category:     CategoryExport,
		OriginalName: "old.csv",
		UploadedBy:   &owner,
		ExpiresAt:    &expiredTime,
	}, bytes.NewReader([]byte("a,b\n1,2\n")))
	if err != nil {
		t.Fatalf("Upload expired export: %v", err)
	}
	if _, dlErr := svc.OpenForDownload(context.Background(), owner, expDTO.ID, false); !errors.As(dlErr, &appErr) || appErr.Code != CodeFileExpired {
		t.Fatalf("expected FILE_EXPIRED, got %v", dlErr)
	}
	expKey := repo.rows[expDTO.ID].StorageKey
	// Seed > defaultGCBatchSize rows from another driver to ensure driver filtering prevents starvation.
	oldTime := time.Now().UTC().Add(-24 * time.Hour)
	for range defaultGCBatchSize + 10 {
		id := uuid.New()
		repo.rows[id] = storagedb.StoredFile{
			ID:            id,
			StorageDriver: "s3",
			StorageKey:    "attachment/" + id.String(),
			Category:      CategoryAttachment,
			DeletedAt:     &oldTime,
		}
	}
	svc.runGC(context.Background())
	if _, ok := repo.rows[expDTO.ID]; ok {
		t.Fatal("expected expired row to be hard-deleted by GC even with >100 other-driver rows")
	}
	if _, err := backend.Stat(context.Background(), expKey); !errors.Is(err, platformstorage.ErrNotFound) {
		t.Fatalf("expected expired object deleted from disk, got err=%v", err)
	}
}

func TestTruncateFieldPreservesUTF8(t *testing.T) {
	got := truncateField("文件分类测试", 7)
	if got != "文件" {
		t.Fatalf("truncateField = %q, want %q", got, "文件")
	}
}

type userScopedPerms struct {
	allow map[string]bool
}

func (p userScopedPerms) HasPermission(_ context.Context, userID uuid.UUID, code string) (bool, error) {
	return p.allow[userID.String()+":"+code], nil
}

func TestBatchDeleteRespectsOwnershipManageAndAvatarGuard(t *testing.T) {
	ownerA := uuid.New()
	ownerB := uuid.New()
	admin := uuid.New()
	perms := userScopedPerms{allow: map[string]bool{
		admin.String() + ":" + PermManage: true,
	}}
	svc, repo, _, _ := newTestService(t, perms)
	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}

	ownFile, err := svc.Upload(context.Background(), &UploadParams{
		Category:     CategoryAttachment,
		OriginalName: "own.png",
		UploadedBy:   &ownerA,
	}, bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("upload ownFile: %v", err)
	}
	otherFile, err := svc.Upload(context.Background(), &UploadParams{
		Category:     CategoryAttachment,
		OriginalName: "other.png",
		UploadedBy:   &ownerB,
	}, bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("upload otherFile: %v", err)
	}
	avatarFile, err := svc.Upload(context.Background(), &UploadParams{
		Category:     CategoryAvatar,
		OriginalName: "avatar.png",
		UploadedBy:   &ownerA,
	}, bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("upload avatarFile: %v", err)
	}

	// Owner without file:manage deletes only their own non-avatar file.
	res, err := svc.BatchDelete(context.Background(), ownerA, &BatchDeleteRequest{
		IDs: []uuid.UUID{ownFile.ID, otherFile.ID, avatarFile.ID},
	})
	if err != nil {
		t.Fatalf("BatchDelete owner: %v", err)
	}
	if res.Affected != 1 {
		t.Fatalf("owner affected = %d, want 1", res.Affected)
	}
	if repo.rows[ownFile.ID].DeletedAt == nil {
		t.Fatal("expected ownFile to be soft-deleted")
	}
	if repo.rows[otherFile.ID].DeletedAt != nil || repo.rows[avatarFile.ID].DeletedAt != nil {
		t.Fatal("otherFile and avatarFile must not be deleted by ownerA")
	}

	// Admin with file:manage deletes otherFile while still skipping avatarFile.
	adminRes, err := svc.BatchDelete(context.Background(), admin, &BatchDeleteRequest{
		IDs: []uuid.UUID{ownFile.ID, otherFile.ID, avatarFile.ID},
	})
	if err != nil {
		t.Fatalf("BatchDelete admin: %v", err)
	}
	if adminRes.Affected != 1 {
		t.Fatalf("admin affected = %d, want 1", adminRes.Affected)
	}
	if repo.rows[otherFile.ID].DeletedAt == nil {
		t.Fatal("expected otherFile to be soft-deleted by admin")
	}
	if repo.rows[avatarFile.ID].DeletedAt != nil {
		t.Fatal("avatarFile must be excluded from batch delete even for admin")
	}
}

func TestServiceWithDynamicLimits(t *testing.T) {
	svc, _, _, _ := newTestService(t, stubPerms{allow: map[string]bool{}})
	svc.WithDynamicLimits(func(_ context.Context) DynamicLimits {
		return DynamicLimits{
			MaxUploadBytes:   8192,
			MaxAvatarBytes:   2048,
			DefaultExportTTL: 48 * time.Hour,
		}
	})

	if got := svc.MaxUploadBytesContext(context.Background()); got != 8192 {
		t.Fatalf("MaxUploadBytesContext = %d, want 8192", got)
	}
	avatarPol, ok := svc.PolicyForContext(context.Background(), CategoryAvatar)
	if !ok || avatarPol.MaxBytes != 2048 {
		t.Fatalf("avatar policy = %+v (ok=%v), want MaxBytes=2048", avatarPol, ok)
	}
	exportPol, ok := svc.PolicyForContext(context.Background(), CategoryExport)
	if !ok || exportPol.MaxBytes != 8192 || exportPol.DefaultTTL != 48*time.Hour {
		t.Fatalf("export policy = %+v (ok=%v), want MaxBytes=8192 DefaultTTL=48h", exportPol, ok)
	}
	brandingPol, ok := svc.PolicyForContext(context.Background(), CategoryBranding)
	if !ok || brandingPol.MaxBytes != 2048 {
		t.Fatalf("branding policy = %+v (ok=%v), want MaxBytes=2048", brandingPol, ok)
	}
}

func TestServiceBrandingAssetLifecycleAndIsolation(t *testing.T) {
	admin := uuid.Must(uuid.NewV7())
	svc, repo, _, _ := newTestService(t, stubPerms{allow: map[string]bool{PermManage: true}})

	pngBytes := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde")
	logoFile, err := svc.Upload(context.Background(), &UploadParams{
		Category:     CategoryBranding,
		OriginalName: "brand.png",
		BizType:      "site_logo",
		BizID:        "default",
		UploadedBy:   &admin,
	}, bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("Upload branding logo: %v", err)
	}

	// SVG branding uploads must be rejected to mitigate stored XSS.
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	if _, svgErr := svc.Upload(context.Background(), &UploadParams{
		Category:     CategoryBranding,
		OriginalName: "evil.svg",
		UploadedBy:   &admin,
	}, bytes.NewReader(svgBytes)); svgErr == nil {
		t.Fatal("expected SVG branding upload to be rejected")
	}

	// OpenBrandingAsset succeeds for active branding images.
	dl, err := svc.OpenBrandingAsset(context.Background(), logoFile.ID)
	if err != nil {
		t.Fatalf("OpenBrandingAsset branding file: %v", err)
	}
	gotBytes, _ := io.ReadAll(dl.Reader)
	_ = dl.Reader.Close()
	if !bytes.Equal(gotBytes, pngBytes) || !dl.Inline {
		t.Fatalf("branding stream mismatch: inline=%v len=%d", dl.Inline, len(gotBytes))
	}

	// OpenBrandingAsset must refuse non-branding categories (private attachments & avatars).
	privateFile, err := svc.Upload(context.Background(), &UploadParams{
		Category:     CategoryAttachment,
		OriginalName: "secret.png",
		UploadedBy:   &admin,
	}, bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("Upload attachment: %v", err)
	}
	if _, privErr := svc.OpenBrandingAsset(context.Background(), privateFile.ID); privErr == nil {
		t.Fatal("expected OpenBrandingAsset to reject non-branding attachment")
	}

	// BatchDelete must skip branding files even for admins holding file:manage.
	batchRes, err := svc.BatchDelete(context.Background(), admin, &BatchDeleteRequest{
		IDs: []uuid.UUID{logoFile.ID, privateFile.ID},
	})
	if err != nil {
		t.Fatalf("BatchDelete: %v", err)
	}
	if batchRes.Affected != 1 || repo.rows[logoFile.ID].DeletedAt != nil {
		t.Fatalf("branding file must be excluded from batch delete: affected=%d deletedAt=%v", batchRes.Affected, repo.rows[logoFile.ID].DeletedAt)
	}
}
