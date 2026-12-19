package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

const driverLocal = "local"

var namespacePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// LocalDiskStore persists binary objects under a confined root directory using
// two-level UUID hex sharding (<root>/<namespace>/<xx>/<yy>/<uuid>) to prevent
// single-directory inode bloat and eliminate path traversal risk.
type LocalDiskStore struct {
	root string
}

// NewLocalDiskStore resolves root to an absolute clean path and ensures it exists.
func NewLocalDiskStore(root string) (*LocalDiskStore, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("local storage root directory must not be empty")
	}
	absRoot, err := filepath.Abs(filepath.Clean(root))
	if err != nil {
		return nil, fmt.Errorf("resolve storage root: %w", err)
	}
	if err := os.MkdirAll(absRoot, 0o750); err != nil {
		return nil, fmt.Errorf("create storage root: %w", err)
	}
	return &LocalDiskStore{root: absRoot}, nil
}

// Driver returns the driver identifier ("local").
func (s *LocalDiskStore) Driver() string {
	return driverLocal
}

// Put streams r to a temporary file inside the target shard directory while
// computing its SHA-256 checksum, then commits it atomically with os.Rename.
func (s *LocalDiskStore) Put(ctx context.Context, key string, r io.Reader, opts PutOptions) (PutResult, error) {
	if err := ctx.Err(); err != nil {
		return PutResult{}, err
	}
	target, canonicalKey, err := s.resolvePath(key)
	if err != nil {
		return PutResult{}, err
	}
	dir := filepath.Dir(target)
	if mkdirErr := os.MkdirAll(dir, 0o750); mkdirErr != nil {
		return PutResult{}, fmt.Errorf("create storage shard dir: %w", mkdirErr)
	}

	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return PutResult{}, fmt.Errorf("create temp storage file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			if rmErr := os.Remove(tmpName); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
				return
			}
		}
	}()

	src := r
	if opts.MaxBytes > 0 {
		src = io.LimitReader(r, opts.MaxBytes+1)
	}

	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(tmp, hasher), src)
	if copyErr != nil {
		if closeErr := tmp.Close(); closeErr != nil {
			return PutResult{}, fmt.Errorf("write storage object: %w (close error: %w)", copyErr, closeErr)
		}
		return PutResult{}, fmt.Errorf("write storage object: %w", copyErr)
	}
	if opts.MaxBytes > 0 && written > opts.MaxBytes {
		if closeErr := tmp.Close(); closeErr != nil {
			return PutResult{}, fmt.Errorf("%w (close error: %w)", ErrTooLarge, closeErr)
		}
		return PutResult{}, ErrTooLarge
	}
	if err := ctx.Err(); err != nil {
		if closeErr := tmp.Close(); closeErr != nil {
			return PutResult{}, fmt.Errorf("%w (close error: %w)", err, closeErr)
		}
		return PutResult{}, err
	}
	if err := tmp.Chmod(0o640); err != nil {
		if closeErr := tmp.Close(); closeErr != nil {
			return PutResult{}, fmt.Errorf("chmod storage object: %w (close error: %w)", err, closeErr)
		}
		return PutResult{}, fmt.Errorf("chmod storage object: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return PutResult{}, fmt.Errorf("close storage object: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return PutResult{}, fmt.Errorf("commit storage object: %w", err)
	}
	cleanup = false

	return PutResult{
		Key:    canonicalKey,
		Size:   written,
		SHA256: hex.EncodeToString(hasher.Sum(nil)),
	}, nil
}

// Open opens a stored object for streaming read.
func (s *LocalDiskStore) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	target, _, err := s.resolvePath(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(target) //nolint:gosec // G304: key is strictly validated as <namespace>/<uuid> and confined to root
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("open storage object: %w", err)
	}
	return f, nil
}

// Stat returns size metadata for a stored object.
func (s *LocalDiskStore) Stat(ctx context.Context, key string) (ObjectInfo, error) {
	if err := ctx.Err(); err != nil {
		return ObjectInfo{}, err
	}
	target, canonicalKey, err := s.resolvePath(key)
	if err != nil {
		return ObjectInfo{}, err
	}
	info, err := os.Stat(target) //nolint:gosec // G304: key is strictly validated as <namespace>/<uuid> and confined to root
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ObjectInfo{}, ErrNotFound
		}
		return ObjectInfo{}, fmt.Errorf("stat storage object: %w", err)
	}
	return ObjectInfo{
		Key:  canonicalKey,
		Size: info.Size(),
	}, nil
}

// Delete removes a stored object if it exists (idempotent).
func (s *LocalDiskStore) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	target, _, err := s.resolvePath(key)
	if err != nil {
		return err
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete storage object: %w", err)
	}
	return nil
}

// BuildKey generates a canonical storage key for namespace and id.
func BuildKey(namespace string, id uuid.UUID) (string, error) {
	ns := strings.ToLower(strings.TrimSpace(namespace))
	if !namespacePattern.MatchString(ns) {
		return "", fmt.Errorf("%w: invalid namespace %q", ErrInvalidKey, namespace)
	}
	if id == uuid.Nil {
		return "", fmt.Errorf("%w: nil uuid", ErrInvalidKey)
	}
	return ns + "/" + id.String(), nil
}

// canonicalizeKey strictly parses <namespace>/<uuid> (or bare <uuid>) into its
// normalized namespace and canonical key shared by all storage drivers.
func canonicalizeKey(key string) (namespace, canonicalKey string, err error) {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return "", "", ErrInvalidKey
	}

	var idStr string
	parts := strings.Split(trimmed, "/")
	switch len(parts) {
	case 1:
		idStr = parts[0]
	case 2:
		namespace = strings.ToLower(parts[0])
		if !namespacePattern.MatchString(namespace) {
			return "", "", ErrInvalidKey
		}
		idStr = parts[1]
	default:
		return "", "", ErrInvalidKey
	}

	id, parseErr := uuid.Parse(idStr)
	if parseErr != nil || id == uuid.Nil {
		return "", "", ErrInvalidKey
	}

	hexName := id.String()
	if namespace != "" {
		return namespace, namespace + "/" + hexName, nil
	}
	return "", hexName, nil
}

// resolvePath strictly parses <namespace>/<uuid> (or bare <uuid>) and confirms
// the resulting sharded path stays strictly inside s.root.
func (s *LocalDiskStore) resolvePath(key string) (target, canonicalKey string, err error) {
	namespace, canonicalKey, err := canonicalizeKey(key)
	if err != nil {
		return "", "", err
	}

	idStr := canonicalKey
	hexName := idStr
	if namespace != "" {
		hexName = strings.TrimPrefix(canonicalKey, namespace+"/")
	}

	// Strip hyphens only for sharding prefix while keeping full UUID as filename.
	compact := strings.ReplaceAll(hexName, "-", "")
	shardA, shardB := compact[:2], compact[2:4]

	var candidate string
	if namespace != "" {
		candidate = filepath.Clean(filepath.Join(s.root, namespace, shardA, shardB, hexName))
	} else {
		candidate = filepath.Clean(filepath.Join(s.root, shardA, shardB, hexName))
	}

	rel, relErr := filepath.Rel(s.root, candidate)
	if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", ErrInvalidKey
	}
	return candidate, canonicalKey, nil
}
