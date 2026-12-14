package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

type memoryEntry struct {
	data      []byte
	expiresAt time.Time
}

// Memory is an in-process Store with TTL support. It is safe for concurrent
// use. Expired entries are removed lazily on access or Clear.
type Memory struct {
	mu    sync.Mutex
	items map[string]memoryEntry
	now   func() time.Time
}

var _ Store = (*Memory)(nil)

// NewMemory creates an empty in-memory cache store.
func NewMemory() *Memory {
	return newMemoryWithClock(time.Now)
}

func newMemoryWithClock(now func() time.Time) *Memory {
	if now == nil {
		now = time.Now
	}
	return &Memory{items: make(map[string]memoryEntry), now: now}
}

// Get decodes the cached JSON value into dest. It returns false, nil on a
// miss or an expired entry.
func (m *Memory) Get(ctx context.Context, key string, dest any) (bool, error) {
	if err := checkContext(ctx); err != nil {
		return false, err
	}
	if err := validateKey(key); err != nil {
		return false, err
	}

	m.mu.Lock()
	entry, ok := m.items[key]
	if ok && m.expired(entry) {
		delete(m.items, key)
		ok = false
	}
	var data []byte
	if ok {
		data = append([]byte(nil), entry.data...)
	}
	m.mu.Unlock()

	if !ok {
		return false, nil
	}
	if err := json.Unmarshal(data, dest); err != nil {
		return false, fmt.Errorf("cache: decode %q: %w", key, err)
	}
	return true, nil
}

// Set stores value as JSON with the given TTL. A TTL <= 0 means no expiration.
func (m *Memory) Set(ctx context.Context, key string, value any, ttl time.Duration) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	if err := validateKey(key); err != nil {
		return err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("cache: encode %q: %w", key, err)
	}
	return m.store(key, data, ttl)
}

func (m *Memory) store(key string, data []byte, ttl time.Duration) error {
	var expiresAt time.Time
	if ttl > 0 {
		expiresAt = m.now().Add(ttl)
	}
	entry := memoryEntry{data: append([]byte(nil), data...), expiresAt: expiresAt}
	m.mu.Lock()
	m.items[key] = entry
	m.mu.Unlock()
	return nil
}

// Delete removes a key. Deleting a missing key is not an error.
func (m *Memory) Delete(ctx context.Context, key string) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	if err := validateKey(key); err != nil {
		return err
	}
	m.mu.Lock()
	delete(m.items, key)
	m.mu.Unlock()
	return nil
}

// Has reports whether a non-expired entry exists.
func (m *Memory) Has(ctx context.Context, key string) (bool, error) {
	if err := checkContext(ctx); err != nil {
		return false, err
	}
	if err := validateKey(key); err != nil {
		return false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.items[key]
	if !ok {
		return false, nil
	}
	if m.expired(entry) {
		delete(m.items, key)
		return false, nil
	}
	return true, nil
}

// Clear removes entries whose key starts with prefix. An empty prefix removes
// all entries.
func (m *Memory) Clear(ctx context.Context, prefix string) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if prefix == "" {
		m.items = make(map[string]memoryEntry)
		return nil
	}
	for key := range m.items {
		if strings.HasPrefix(key, prefix) {
			delete(m.items, key)
		}
	}
	return nil
}

// Remember returns the cached value for key, or calls fn on a miss, stores the
// result, and decodes it into dest. It returns true when the value came from
// the cache.
func (m *Memory) Remember(ctx context.Context, key string, ttl time.Duration, fn func(context.Context) (any, error), dest any) (bool, error) {
	if err := checkContext(ctx); err != nil {
		return false, err
	}
	if err := validateKey(key); err != nil {
		return false, err
	}
	if fn == nil {
		return false, ErrNilCallback
	}
	if found, err := m.Get(ctx, key, dest); err != nil || found {
		return found, err
	}

	value, err := fn(ctx)
	if err != nil {
		return false, err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return false, fmt.Errorf("cache: encode %q: %w", key, err)
	}
	if err := json.Unmarshal(data, dest); err != nil {
		return false, fmt.Errorf("cache: decode %q: %w", key, err)
	}
	if err := m.store(key, data, ttl); err != nil {
		return false, err
	}
	return false, nil
}

func (m *Memory) expired(entry memoryEntry) bool {
	return !entry.expiresAt.IsZero() && !m.now().Before(entry.expiresAt)
}
