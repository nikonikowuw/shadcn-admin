// Package storage defines a backend-agnostic binary object storage contract
// with a default local disk implementation and MIME magic-byte validation.
// Alternative backends (such as S3-compatible object storage) implement Store.
package storage

import (
	"context"
	"errors"
	"io"
)

// Sentinel errors returned by Store implementations and validation helpers.
var (
	ErrNotFound     = errors.New("storage object not found")
	ErrInvalidKey   = errors.New("invalid storage object key")
	ErrTooLarge     = errors.New("storage object exceeds maximum size")
	ErrEmptyFile    = errors.New("storage object is empty")
	ErrInvalidMIME  = errors.New("storage object mime type is not allowed")
	ErrInvalidOOXML = errors.New("storage object is not a valid OOXML package")
)

// PutOptions configures object write behavior across local and object-store drivers.
type PutOptions struct {
	// ContentType is the server-verified canonical MIME type.
	ContentType string
	// MaxBytes rejects streams exceeding this byte count when > 0.
	MaxBytes int64
	// Metadata carries optional backend-specific attributes (e.g. S3 user metadata).
	Metadata map[string]string
}

// PutResult summarizes a committed object write.
type PutResult struct {
	Key    string
	Size   int64
	SHA256 string
}

// ObjectInfo reports metadata about a stored object without opening its body.
type ObjectInfo struct {
	Key  string
	Size int64
}

// Store abstracts binary object persistence so local disk can be swapped for
// S3-compatible storage without modifying business modules.
type Store interface {
	Driver() string
	Put(ctx context.Context, key string, r io.Reader, opts PutOptions) (PutResult, error)
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
	Stat(ctx context.Context, key string) (ObjectInfo, error)
}
