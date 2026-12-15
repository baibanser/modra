package cache_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baibanser/modra/cache"
)

func TestMemoryRoundTrip(t *testing.T) {
	ctx := context.Background()
	store := cache.NewMemory()

	type profile struct {
		Name string   `json:"name"`
		Tags []string `json:"tags"`
	}
	want := profile{Name: "alice", Tags: []string{"admin", "editor"}}
	if err := store.Set(ctx, "profile", want, time.Minute); err != nil {
		t.Fatalf("Set: %v", err)
	}
	var got profile
	found, err := store.Get(ctx, "profile", &got)
	if err != nil || !found {
		t.Fatalf("Get = %v, %v", found, err)
	}
	if got.Name != want.Name || len(got.Tags) != 2 || got.Tags[1] != "editor" {
		t.Fatalf("got = %#v", got)
	}

	// Values are copied on read and write.
	got.Tags[0] = "mutated"
	var again profile
	if found, err := store.Get(ctx, "profile", &again); err != nil || !found || again.Tags[0] != "admin" {
		t.Fatalf("second Get = %v, %v, %#v", found, err, again)
	}

	if err := store.Delete(ctx, "profile"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if ok, err := store.Has(ctx, "profile"); err != nil || ok {
		t.Fatalf("Has after Delete = %v, %v", ok, err)
	}
	var untouched string
	if found, err := store.Get(ctx, "profile", &untouched); err != nil || found {
		t.Fatalf("Get missing = %v, %v", found, err)
	}
}

func TestRemember(t *testing.T) {
	ctx := context.Background()
	store := cache.NewMemory()
	calls := 0
	load := func(context.Context) (any, error) {
		calls++
		return "computed", nil
	}

	var out string
	hit, err := store.Remember(ctx, "key", time.Minute, load, &out)
	if err != nil || hit || calls != 1 || out != "computed" {
		t.Fatalf("first Remember = %v, %v, calls=%d, out=%q", hit, err, calls, out)
	}
	out = ""
	hit, err = store.Remember(ctx, "key", time.Minute, load, &out)
	if err != nil || !hit || calls != 1 || out != "computed" {
		t.Fatalf("second Remember = %v, %v, calls=%d, out=%q", hit, err, calls, out)
	}

	boom := errors.New("boom")
	calls = 0
	if _, err := store.Remember(ctx, "fail", time.Minute, func(context.Context) (any, error) {
		calls++
		return nil, boom
	}, new(string)); !errors.Is(err, boom) {
		t.Fatalf("failing Remember err = %v", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d", calls)
	}
	if ok, _ := store.Has(ctx, "fail"); ok {
		t.Fatal("failed Remember should not cache a value")
	}
}

func TestNamespace(t *testing.T) {
	ctx := context.Background()
	base := cache.NewMemory()

	blog, err := cache.Namespace(base, "blog")
	if err != nil {
		t.Fatalf("Namespace: %v", err)
	}
	admin, err := cache.Namespace(base, "admin")
	if err != nil {
		t.Fatalf("Namespace: %v", err)
	}
	if err := blog.Set(ctx, "latest", 1, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := admin.Set(ctx, "latest", 2, time.Minute); err != nil {
		t.Fatal(err)
	}
	if ok, _ := blog.Has(ctx, "latest"); !ok {
		t.Fatal("blog latest missing")
	}
	var out int
	if found, err := admin.Get(ctx, "latest", &out); err != nil || !found || out != 2 {
		t.Fatalf("admin latest = %d, %v, %v", out, found, err)
	}
	if ok, _ := base.Has(ctx, "module:blog:latest"); !ok {
		t.Fatal("base store should contain namespaced key")
	}
	if ok, _ := base.Has(ctx, "latest"); ok {
		t.Fatal("base store should not contain unprefixed key")
	}

	if err := blog.Clear(ctx, ""); err != nil {
		t.Fatalf("Clear blog: %v", err)
	}
	if ok, _ := blog.Has(ctx, "latest"); ok {
		t.Fatal("blog latest should be cleared")
	}
	if ok, _ := admin.Has(ctx, "latest"); !ok {
		t.Fatal("admin latest should not be cleared by blog namespace")
	}

	calls := 0
	ns, err := cache.WithPrefix(base, "custom:")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ns.Remember(ctx, "v", time.Minute, func(context.Context) (any, error) {
		calls++
		return 42, nil
	}, &out); err != nil {
		t.Fatalf("namespaced Remember: %v", err)
	}
	if out != 42 || calls != 1 {
		t.Fatalf("out = %d, calls = %d", out, calls)
	}
	if ok, _ := base.Has(ctx, "custom:v"); !ok {
		t.Fatal("namespaced Remember did not use prefix")
	}
}

func TestNamespaceValidation(t *testing.T) {
	base := cache.NewMemory()
	if _, err := cache.Namespace(nil, "blog"); !errors.Is(err, cache.ErrNilStore) {
		t.Fatalf("nil store err = %v", err)
	}
	if _, err := cache.WithPrefix(nil, "x:"); !errors.Is(err, cache.ErrNilStore) {
		t.Fatalf("nil store err = %v", err)
	}
	for _, name := range []string{"", "Blog", "bad:name", "bad name"} {
		if _, err := cache.Namespace(base, name); !errors.Is(err, cache.ErrInvalidNamespace) {
			t.Fatalf("Namespace(%q) err = %v", name, err)
		}
	}
	same, err := cache.WithPrefix(base, "")
	if err != nil || same != base {
		t.Fatalf("empty prefix = %v, %v; want base store", same, err)
	}
}

func ExampleNewMemory() {
	ctx := context.Background()
	store := cache.NewMemory()
	_ = store.Set(ctx, "greeting", "hello", time.Minute)

	var greeting string
	found, _ := store.Get(ctx, "greeting", &greeting)
	fmt.Println(found, greeting)
	// Output: true hello
}

func TestRememberSingleFlightAndZeroValue(t *testing.T) {
	var store cache.Memory
	ctx := context.Background()
	var calls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	loader := func(context.Context) (any, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release
		return "value", nil
	}
	const waiters = 8
	var wg sync.WaitGroup
	results := make(chan string, waiters)
	errs := make(chan error, waiters)
	for i := 0; i < waiters; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var out string
			_, err := store.Remember(ctx, "key", time.Minute, loader, &out)
			if err != nil {
				errs <- err
				return
			}
			results <- out
		}()
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("loader did not start")
	}
	select {
	case err := <-errs:
		t.Fatalf("unexpected error while loader blocked: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	wg.Wait()
	close(errs)
	close(results)
	for err := range errs {
		t.Fatalf("Remember err = %v", err)
	}
	for out := range results {
		if out != "value" {
			t.Fatalf("out = %q", out)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("loader calls = %d, want 1", calls.Load())
	}
}

func TestRememberWaiterContextCancellation(t *testing.T) {
	store := cache.NewMemory()
	ctx := context.Background()
	started := make(chan struct{})
	release := make(chan struct{})
	loaderDone := make(chan error, 1)
	go func() {
		var out string
		_, err := store.Remember(ctx, "key", time.Minute, func(context.Context) (any, error) {
			close(started)
			<-release
			return "v", nil
		}, &out)
		loaderDone <- err
	}()
	<-started
	waiterCtx, cancel := context.WithCancel(ctx)
	cancel()
	var out string
	if _, err := store.Remember(waiterCtx, "key", time.Minute, func(context.Context) (any, error) {
		t.Error("waiter should not run loader")
		return nil, nil
	}, &out); !errors.Is(err, context.Canceled) {
		t.Fatalf("waiter err = %v, want canceled", err)
	}
	close(release)
	if err := <-loaderDone; err != nil {
		t.Fatalf("loader err = %v", err)
	}
}

func TestWithPrefixNormalizesDelimiter(t *testing.T) {
	ctx := context.Background()
	base := cache.NewMemory()
	app, err := cache.WithPrefix(base, "app")
	if err != nil {
		t.Fatal(err)
	}
	apple, err := cache.WithPrefix(base, "apple")
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Set(ctx, "x", 1, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := apple.Set(ctx, "x", 2, time.Minute); err != nil {
		t.Fatal(err)
	}
	if ok, _ := base.Has(ctx, "app:x"); !ok {
		t.Fatal("normalized prefix key missing")
	}
	if ok, _ := base.Has(ctx, "apple:x"); !ok {
		t.Fatal("sibling prefix key missing")
	}
	if err := app.Clear(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if ok, _ := app.Has(ctx, "x"); ok {
		t.Fatal("app key not cleared")
	}
	if ok, _ := apple.Has(ctx, "x"); !ok {
		t.Fatal("sibling apple prefix cleared")
	}
}
