package cache

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMemoryTTLWithClock(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	m := newMemoryWithClock(func() time.Time { return now })
	ctx := context.Background()

	if err := m.Set(ctx, "key", "value", time.Minute); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if ok, err := m.Has(ctx, "key"); err != nil || !ok {
		t.Fatalf("Has = %v, %v", ok, err)
	}
	now = now.Add(59 * time.Second)
	if ok, err := m.Has(ctx, "key"); err != nil || !ok {
		t.Fatalf("Has before expiry = %v, %v", ok, err)
	}
	now = now.Add(2 * time.Second)
	if ok, err := m.Has(ctx, "key"); err != nil || ok {
		t.Fatalf("Has after expiry = %v, %v", ok, err)
	}
	var out string
	if found, err := m.Get(ctx, "key", &out); err != nil || found {
		t.Fatalf("Get after expiry = %v, %v", found, err)
	}
	if len(m.items) != 0 {
		t.Fatalf("expired entry was not removed: %d entries", len(m.items))
	}
}

func TestMemoryNoExpiry(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	m := newMemoryWithClock(func() time.Time { return now })
	ctx := context.Background()

	for i, ttl := range []time.Duration{0, -time.Second} {
		key := "key" + string(rune('a'+i))
		if err := m.Set(ctx, key, i, ttl); err != nil {
			t.Fatalf("Set(%v): %v", ttl, err)
		}
	}
	now = now.Add(10 * 365 * 24 * time.Hour)
	for i, key := range []string{"keya", "keyb"} {
		if ok, err := m.Has(ctx, key); err != nil || !ok {
			t.Fatalf("Has(%s) = %v, %v", key, ok, err)
		}
		var out int
		if found, err := m.Get(ctx, key, &out); err != nil || !found || out != i {
			t.Fatalf("Get(%s) = %d, %v, %v", key, out, found, err)
		}
	}
}

func TestMemoryClearPrefix(t *testing.T) {
	m := newMemoryWithClock(nil)
	ctx := context.Background()
	for _, key := range []string{"a:1", "a:2", "b:1"} {
		if err := m.Set(ctx, key, 1, time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.Clear(ctx, "a:"); err != nil {
		t.Fatalf("Clear prefix: %v", err)
	}
	if ok, _ := m.Has(ctx, "a:1"); ok {
		t.Fatal("a:1 should be cleared")
	}
	if ok, _ := m.Has(ctx, "b:1"); !ok {
		t.Fatal("b:1 should remain")
	}
	if err := m.Clear(ctx, ""); err != nil {
		t.Fatalf("Clear all: %v", err)
	}
	if len(m.items) != 0 {
		t.Fatalf("entries = %d", len(m.items))
	}
}

func TestMemoryRememberWithClock(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	m := newMemoryWithClock(func() time.Time { return now })
	ctx := context.Background()

	calls := 0
	load := func(context.Context) (any, error) {
		calls++
		return map[string]any{"n": calls}, nil
	}
	var out map[string]int
	hit, err := m.Remember(ctx, "profile", time.Minute, load, &out)
	if err != nil || hit || calls != 1 || out["n"] != 1 {
		t.Fatalf("first Remember: hit=%v err=%v calls=%d out=%v", hit, err, calls, out)
	}
	hit, err = m.Remember(ctx, "profile", time.Minute, load, &out)
	if err != nil || !hit || calls != 1 || out["n"] != 1 {
		t.Fatalf("second Remember: hit=%v err=%v calls=%d out=%v", hit, err, calls, out)
	}

	now = now.Add(2 * time.Minute)
	hit, err = m.Remember(ctx, "profile", time.Minute, load, &out)
	if err != nil || hit || calls != 2 || out["n"] != 2 {
		t.Fatalf("after expiry Remember: hit=%v err=%v calls=%d out=%v", hit, err, calls, out)
	}
}

func TestMemoryValidationAndContext(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()

	for _, key := range []string{"", "   "} {
		if _, err := m.Get(ctx, key, new(string)); !errors.Is(err, ErrInvalidKey) {
			t.Fatalf("Get(%q) err = %v", key, err)
		}
		if err := m.Set(ctx, key, 1, 0); !errors.Is(err, ErrInvalidKey) {
			t.Fatalf("Set(%q) err = %v", key, err)
		}
		if _, err := m.Has(ctx, key); !errors.Is(err, ErrInvalidKey) {
			t.Fatalf("Has(%q) err = %v", key, err)
		}
		if err := m.Delete(ctx, key); !errors.Is(err, ErrInvalidKey) {
			t.Fatalf("Delete(%q) err = %v", key, err)
		}
	}
	if err := m.Set(ctx, "k", make(chan int), 0); err == nil {
		t.Fatal("Set with non-JSON value succeeded")
	}
	if _, err := m.Remember(ctx, "k", 0, nil, new(int)); !errors.Is(err, ErrNilCallback) {
		t.Fatalf("Remember(nil) err = %v", err)
	}
	if _, err := m.Remember(ctx, "k", 0, func(context.Context) (any, error) {
		return "not an int", nil
	}, new(int)); err == nil {
		t.Fatal("Remember with incompatible dest succeeded")
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := m.Set(canceled, "k", 1, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("Set canceled err = %v", err)
	}
	if _, err := m.Get(canceled, "k", new(int)); !errors.Is(err, context.Canceled) {
		t.Fatalf("Get canceled err = %v", err)
	}
	if err := m.Set(nil, "k", 1, 0); err != nil { //nolint:staticcheck // nil context is treated as background
		t.Fatalf("Set(nil ctx): %v", err)
	}
}

func TestMemoryConcurrent(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				key := "shared"
				if j%2 == 0 {
					key = "worker:" + string(rune('a'+i))
				}
				_ = m.Set(ctx, key, i+j, time.Minute)
				var out int
				_, _ = m.Get(ctx, key, &out)
				_, _ = m.Has(ctx, key)
				if j%10 == 0 {
					_ = m.Delete(ctx, key)
				}
			}
		}(i)
	}
	wg.Wait()
	if err := m.Clear(ctx, "worker:"); err != nil {
		t.Fatalf("Clear: %v", err)
	}
}

func TestMemoryExpiredCleanupOnWrites(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	m := newMemoryWithClock(func() time.Time { return now })
	ctx := context.Background()
	for i := 0; i < 10; i++ {
		if err := m.Set(ctx, "old"+string(rune('a'+i)), i, time.Second); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(time.Minute)
	for i := 0; i < 256; i++ {
		if err := m.Set(ctx, "new"+string(rune(i%26))+"-"+string(rune('a'+i/26)), i, 0); err != nil {
			t.Fatal(err)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for key := range m.items {
		if strings.HasPrefix(key, "old") {
			t.Fatalf("expired key %q survived periodic cleanup", key)
		}
	}
}
