package asynctask

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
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

// LocalDiskStore persists artifacts under a single confined root directory.
// Keys must be valid UUID strings to eliminate path traversal risk.
type LocalDiskStore struct {
	root string
}

// NewLocalDiskStore resolves root to an absolute clean path and ensures it exists.
func NewLocalDiskStore(root string) (*LocalDiskStore, error) {
	absRoot, err := filepath.Abs(filepath.Clean(root))
	if err != nil {
		return nil, fmt.Errorf("resolve artifact dir: %w", err)
	}
	if err := os.MkdirAll(absRoot, 0o750); err != nil {
		return nil, fmt.Errorf("create artifact dir: %w", err)
	}
	return &LocalDiskStore{root: absRoot}, nil
}

// Put writes content atomically to a UUID-named file under root.
func (s *LocalDiskStore) Put(_ context.Context, key string, r io.Reader) (int64, error) {
	target, err := s.resolvePath(key)
	if err != nil {
		return 0, err
	}

	tmp, err := os.CreateTemp(s.root, ".tmp-*")
	if err != nil {
		return 0, fmt.Errorf("create temp artifact: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			if rmErr := os.Remove(tmpName); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
				// Best-effort cleanup of abandoned temp file.
				return
			}
		}
	}()

	written, copyErr := io.Copy(tmp, r)
	if copyErr != nil {
		if closeErr := tmp.Close(); closeErr != nil {
			return 0, fmt.Errorf("write artifact: %w (close error: %w)", copyErr, closeErr)
		}
		return 0, fmt.Errorf("write artifact: %w", copyErr)
	}
	if err := tmp.Chmod(0o640); err != nil {
		if closeErr := tmp.Close(); closeErr != nil {
			return 0, fmt.Errorf("chmod artifact: %w (close error: %w)", err, closeErr)
		}
		return 0, fmt.Errorf("chmod artifact: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return 0, fmt.Errorf("close artifact: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return 0, fmt.Errorf("commit artifact: %w", err)
	}
	cleanup = false
	return written, nil
}

// Open opens a stored artifact for streaming download.
func (s *LocalDiskStore) Open(_ context.Context, key string) (io.ReadCloser, error) {
	target, err := s.resolvePath(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(target) //nolint:gosec // G304: key is strictly validated as UUID and confined to root
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, os.ErrNotExist
		}
		return nil, fmt.Errorf("open artifact: %w", err)
	}
	return f, nil
}

// Delete removes an artifact file if it exists.
func (s *LocalDiskStore) Delete(_ context.Context, key string) error {
	target, err := s.resolvePath(key)
	if err != nil {
		return err
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete artifact: %w", err)
	}
	return nil
}

func (s *LocalDiskStore) resolvePath(key string) (string, error) {
	id, err := uuid.Parse(strings.TrimSpace(key))
	if err != nil {
		return "", fmt.Errorf("invalid artifact key: %w", err)
	}
	candidate := filepath.Clean(filepath.Join(s.root, id.String()))
	rel, err := filepath.Rel(s.root, candidate)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || strings.Contains(rel, string(filepath.Separator)) {
		return "", errors.New("artifact path escapes storage root")
	}
	return candidate, nil
}
