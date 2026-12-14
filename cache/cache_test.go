package cache_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/modra-framework/modra/cache"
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
