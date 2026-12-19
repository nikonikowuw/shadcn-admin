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
// only requires implementing these three methods.
type ArtifactStore interface {
	Put(ctx context.Context, key string, r io.Reader) (int64, error)
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

// LocalDiskStore adapts platform/storage.LocalDiskStore for task artifacts,
// inheriting UUID validation, two-level directory sharding, atomic writes, and ctx checks.
type LocalDiskStore struct {
	inner *platformstorage.LocalDiskStore
}

// NewLocalDiskStore resolves root to an absolute clean path and ensures it exists.
func NewLocalDiskStore(root string) (*LocalDiskStore, error) {
	inner, err := platformstorage.NewLocalDiskStore(root)
	if err != nil {
		return nil, err
	}
	return &LocalDiskStore{inner: inner}, nil
}

// Put writes content atomically to a UUID-named sharded file under root.
func (s *LocalDiskStore) Put(ctx context.Context, key string, r io.Reader) (int64, error) {
	res, err := s.inner.Put(ctx, key, r, platformstorage.PutOptions{})
	if err != nil {
		return 0, err
	}
	return res.Size, nil
}

// Open opens a stored artifact for streaming download, mapping ErrNotFound to os.ErrNotExist.
func (s *LocalDiskStore) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	rc, err := s.inner.Open(ctx, key)
	if err != nil {
		if errors.Is(err, platformstorage.ErrNotFound) {
			return nil, os.ErrNotExist
		}
		return nil, err
	}
	return rc, nil
}

// Delete removes an artifact file if it exists.
func (s *LocalDiskStore) Delete(ctx context.Context, key string) error {
	return s.inner.Delete(ctx, key)
}
