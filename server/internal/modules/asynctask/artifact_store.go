package asynctask

import (
	"context"
	"errors"
	"io"
	"os"

	platformstorage "tianshu/server/internal/platform/storage"
)

// ArtifactMeta describes a stored downloadable task artifact.
type ArtifactMeta struct {
	Name string
	Key  string
	Mime string
	Size int64
}

// ArtifactStore abstracts binary storage for generated task artifacts.
// Swapping the default local disk implementation for object storage (e.g. S3)
// only requires implementing these four methods.
type ArtifactStore interface {
	Put(ctx context.Context, key string, r io.Reader) (int64, error)
	PutBounded(ctx context.Context, key string, r io.Reader, maxBytes int64) (int64, error)
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

// StoreAdapter adapts any platformstorage.Store (local disk, S3, ...) to the
// artifact store contract, mapping storage sentinel errors to os.ErrNotExist
// so the task service keeps its existing missing-artifact handling.
type StoreAdapter struct {
	inner platformstorage.Store
}

// NewArtifactStore wraps a platform storage backend for task artifacts.
func NewArtifactStore(inner platformstorage.Store) *StoreAdapter {
	return &StoreAdapter{inner: inner}
}

// Put writes content atomically through the underlying store.
func (s *StoreAdapter) Put(ctx context.Context, key string, r io.Reader) (int64, error) {
	return s.PutBounded(ctx, key, r, 0)
}

// PutBounded writes content atomically while enforcing a maximum object size.
func (s *StoreAdapter) PutBounded(ctx context.Context, key string, r io.Reader, maxBytes int64) (int64, error) {
	res, err := s.inner.Put(ctx, key, r, platformstorage.PutOptions{MaxBytes: maxBytes})
	if err != nil {
		return 0, err
	}
	return res.Size, nil
}

// Open opens a stored artifact for streaming download, mapping ErrNotFound to os.ErrNotExist.
func (s *StoreAdapter) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	rc, err := s.inner.Open(ctx, key)
	if err != nil {
		if errors.Is(err, platformstorage.ErrNotFound) {
			return nil, os.ErrNotExist
		}
		return nil, err
	}
	return rc, nil
}

// Delete removes an artifact if it exists.
func (s *StoreAdapter) Delete(ctx context.Context, key string) error {
	return s.inner.Delete(ctx, key)
}

// LocalDiskStore adapts platform/storage.LocalDiskStore for task artifacts,
// inheriting UUID validation, two-level directory sharding, atomic writes, and ctx checks.
type LocalDiskStore struct {
	*StoreAdapter
}

// NewLocalDiskStore resolves root to an absolute clean path and ensures it exists.
func NewLocalDiskStore(root string) (*LocalDiskStore, error) {
	inner, err := platformstorage.NewLocalDiskStore(root)
	if err != nil {
		return nil, err
	}
	return &LocalDiskStore{StoreAdapter: NewArtifactStore(inner)}, nil
}
