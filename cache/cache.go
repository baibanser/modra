package cache

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	// ErrNilStore is returned when a nil Store is wrapped or passed to a helper.
	ErrNilStore = errors.New("cache: nil store")

	// ErrInvalidKey is returned for empty cache keys.
	ErrInvalidKey = errors.New("cache: invalid key")

	// ErrInvalidNamespace is returned for invalid module namespaces.
	ErrInvalidNamespace = errors.New("cache: invalid namespace")

	// ErrNilCallback is returned when Remember has no loader callback.
	ErrNilCallback = errors.New("cache: nil remember callback")
)

// Store is a namespaced cache backend. Values are JSON encoded, so callers
// must use JSON-serializable types. Keys are opaque strings; an empty key is
// invalid. Clear removes only keys with the given prefix ("" clears all).
type Store interface {
	Get(ctx context.Context, key string, dest any) (bool, error)
	Set(ctx context.Context, key string, value any, ttl time.Duration) error
	Delete(ctx context.Context, key string) error
	Has(ctx context.Context, key string) (bool, error)
	Clear(ctx context.Context, prefix string) error
	Remember(ctx context.Context, key string, ttl time.Duration, fn func(context.Context) (any, error), dest any) (bool, error)
}

// WithPrefix wraps store so every key is prefixed with prefix. An empty prefix
// returns store unchanged. A non-empty prefix without a trailing ':' or '/' has
// ':' appended so sibling prefixes do not overlap during Clear.
func WithPrefix(store Store, prefix string) (Store, error) {
	if store == nil {
		return nil, ErrNilStore
	}
	if prefix == "" {
		return store, nil
	}
	if !strings.HasSuffix(prefix, ":") && !strings.HasSuffix(prefix, "/") {
		prefix += ":"
	}
	return &prefixed{store: store, prefix: prefix}, nil
}

// Namespace wraps store with the module namespace prefix "module:<module>:".
func Namespace(store Store, module string) (Store, error) {
	if store == nil {
		return nil, ErrNilStore
	}
	if !validNamespace(module) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidNamespace, module)
	}
	return &prefixed{store: store, prefix: "module:" + module + ":"}, nil
}

func validNamespace(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9':
		case r == '_' || r == '-':
		default:
			return false
		}
	}
	return true
}

func validateKey(key string) error {
	if strings.TrimSpace(key) == "" {
		return ErrInvalidKey
	}
	return nil
}

func checkContext(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

type prefixed struct {
	store  Store
	prefix string
}

func (p *prefixed) Get(ctx context.Context, key string, dest any) (bool, error) {
	if err := validateKey(key); err != nil {
		return false, err
	}
	return p.store.Get(ctx, p.prefix+key, dest)
}

func (p *prefixed) Set(ctx context.Context, key string, value any, ttl time.Duration) error {
	if err := validateKey(key); err != nil {
		return err
	}
	return p.store.Set(ctx, p.prefix+key, value, ttl)
}

func (p *prefixed) Delete(ctx context.Context, key string) error {
	if err := validateKey(key); err != nil {
		return err
	}
	return p.store.Delete(ctx, p.prefix+key)
}

func (p *prefixed) Has(ctx context.Context, key string) (bool, error) {
	if err := validateKey(key); err != nil {
		return false, err
	}
	return p.store.Has(ctx, p.prefix+key)
}

func (p *prefixed) Clear(ctx context.Context, prefix string) error {
	return p.store.Clear(ctx, p.prefix+prefix)
}

func (p *prefixed) Remember(ctx context.Context, key string, ttl time.Duration, fn func(context.Context) (any, error), dest any) (bool, error) {
	if err := validateKey(key); err != nil {
		return false, err
	}
	return p.store.Remember(ctx, p.prefix+key, ttl, fn, dest)
}
