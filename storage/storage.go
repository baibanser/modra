package storage

import (
	"context"
	"errors"
	"io"
)

var (
	// ErrNotFound is returned when a file does not exist.
	ErrNotFound = errors.New("storage: not found")

	// ErrInvalidPath is returned for paths that are empty, absolute, or escape
	// the disk root.
	ErrInvalidPath = errors.New("storage: invalid path")

	// ErrNilReader is returned when Put is called with a nil reader.
	ErrNilReader = errors.New("storage: nil reader")
)

// Disk is a file storage backend. Paths are relative, slash-separated, and must
// not escape the disk root.
type Disk interface {
	Put(ctx context.Context, path string, r io.Reader) error
	Get(ctx context.Context, path string) (io.ReadCloser, error)
	Delete(ctx context.Context, path string) error
	Exists(ctx context.Context, path string) (bool, error)
	URL(path string) string
}
