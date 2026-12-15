package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Local stores files under a root directory. Path traversal and symlink
// escapes are rejected via os.Root.
type Local struct {
	root    *os.Root
	absRoot string
	baseURL string
}

var _ Disk = (*Local)(nil)

// LocalOption configures a Local disk.
type LocalOption func(*Local)

// WithBaseURL sets the public URL prefix returned by URL (for example
// "/uploads" or "https://cdn.example.com/files").
func WithBaseURL(base string) LocalOption {
	return func(l *Local) {
		l.baseURL = strings.TrimRight(base, "/")
	}
}

// NewLocal opens (creating if needed) a local disk rooted at dir.
func NewLocal(dir string, opts ...LocalOption) (*Local, error) {
	if dir == "" {
		return nil, errors.New("storage: empty root directory")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("storage: resolve root: %w", err)
	}
	//nolint:gosec // public stored files are served from this directory.
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, fmt.Errorf("storage: create root: %w", err)
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, fmt.Errorf("storage: open root: %w", err)
	}
	l := &Local{root: root, absRoot: abs}
	for _, opt := range opts {
		if opt != nil {
			opt(l)
		}
	}
	return l, nil
}

// Root returns the absolute root directory.
func (l *Local) Root() string { return l.absRoot }

// Close releases the root directory handle.
func (l *Local) Close() error {
	if l == nil || l.root == nil {
		return nil
	}
	return l.root.Close()
}

// Put writes r to path atomically. Parent directories are created as needed.
func (l *Local) Put(ctx context.Context, p string, r io.Reader) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	if r == nil {
		return ErrNilReader
	}
	if l == nil || l.root == nil {
		return errors.New("storage: closed local disk")
	}
	clean, err := normalizePath(p)
	if err != nil {
		return err
	}
	rel := filepath.FromSlash(clean)
	dir := filepath.Dir(rel)
	if dir != "." {
		if err := l.root.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // public stored files are served from this directory.
			return fmt.Errorf("storage: create directory: %w", err)
		}
	}

	tmp, err := tempName(dir)
	if err != nil {
		return err
	}
	f, err := l.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("storage: create temp file: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = l.root.Remove(tmp)
		}
	}()

	if err := copyWithContext(ctx, f, r); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Chmod(0o644); err != nil {
		_ = f.Close()
		return fmt.Errorf("storage: chmod temp file: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return fmt.Errorf("storage: sync temp file: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("storage: close temp file: %w", err)
	}
	if err := l.root.Rename(tmp, rel); err != nil {
		return fmt.Errorf("storage: rename temp file: %w", err)
	}
	syncDir(l.absRoot, dir)
	cleanup = false
	return nil
}

func syncDir(root, dir string) {
	path := root
	if dir != "." && dir != "" {
		path = filepath.Join(root, dir)
	}
	d, err := os.Open(path) //nolint:gosec // path is confined under the local storage root.
	if err != nil {
		return
	}
	_ = d.Sync()
	_ = d.Close()
}

// Get opens path for reading. Missing files return ErrNotFound.
func (l *Local) Get(ctx context.Context, p string) (io.ReadCloser, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	if l == nil || l.root == nil {
		return nil, errors.New("storage: closed local disk")
	}
	clean, err := normalizePath(p)
	if err != nil {
		return nil, err
	}
	rel := filepath.FromSlash(clean)
	f, err := l.root.Open(rel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("storage: open file: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("storage: stat file: %w", err)
	}
	if info.IsDir() {
		_ = f.Close()
		return nil, ErrNotFound
	}
	return f, nil
}

// Delete removes path. Missing files return ErrNotFound.
func (l *Local) Delete(ctx context.Context, p string) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	if l == nil || l.root == nil {
		return errors.New("storage: closed local disk")
	}
	clean, err := normalizePath(p)
	if err != nil {
		return err
	}
	rel := filepath.FromSlash(clean)
	info, err := l.root.Lstat(rel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrNotFound
		}
		return fmt.Errorf("storage: stat file: %w", err)
	}
	if info.IsDir() {
		return ErrNotFound
	}
	if err := l.root.Remove(rel); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrNotFound
		}
		return fmt.Errorf("storage: remove file: %w", err)
	}
	return nil
}

// Exists reports whether path is an existing file.
func (l *Local) Exists(ctx context.Context, p string) (bool, error) {
	if err := checkContext(ctx); err != nil {
		return false, err
	}
	if l == nil || l.root == nil {
		return false, errors.New("storage: closed local disk")
	}
	clean, err := normalizePath(p)
	if err != nil {
		return false, err
	}
	rel := filepath.FromSlash(clean)
	info, err := l.root.Stat(rel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("storage: stat file: %w", err)
	}
	return !info.IsDir(), nil
}

// URL returns the public URL for path. With no base URL, path is returned with
// a leading slash. Invalid paths return "".
func (l *Local) URL(p string) string {
	rel, err := normalizePath(p)
	if err != nil {
		return ""
	}
	segments := strings.Split(rel, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	escaped := strings.Join(segments, "/")
	base := ""
	if l != nil {
		base = l.baseURL
	}
	if base == "" {
		return "/" + escaped
	}
	return base + "/" + escaped
}

func normalizePath(p string) (string, error) {
	if p == "" || strings.ContainsRune(p, 0) || strings.Contains(p, `\`) || strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") {
		return "", fmt.Errorf("%w: %q", ErrInvalidPath, p)
	}
	rel := path.Clean(p)
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("%w: %q", ErrInvalidPath, p)
	}
	if strings.HasPrefix(path.Base(rel), ".modra-") {
		return "", fmt.Errorf("%w: %q", ErrInvalidPath, p)
	}
	return rel, nil
}

func tempName(dir string) (string, error) {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("storage: temp name: %w", err)
	}
	name := ".modra-" + hex.EncodeToString(buf[:]) + ".tmp"
	if dir == "." {
		return name, nil
	}
	return filepath.Join(dir, name), nil
}

func copyWithContext(ctx context.Context, dst io.Writer, src io.Reader) error {
	buf := make([]byte, 32*1024)
	for {
		if err := checkContext(ctx); err != nil {
			return err
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			if _, err := dst.Write(buf[:n]); err != nil {
				return fmt.Errorf("storage: write file: %w", err)
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			return fmt.Errorf("storage: read source: %w", readErr)
		}
	}
}

func checkContext(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}
