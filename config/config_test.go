package config

import (
	"errors"
	"testing"
	"time"
)

func TestViewGetAndSub(t *testing.T) {
	v := New(map[string]any{
		"app":    map[string]any{"name": "modra"},
		"number": 10,
	})

	if got, ok := v.Get("app.name"); !ok || got != "modra" {
		t.Fatalf("app.name = %#v, ok=%v", got, ok)
	}
	if got, ok := v.Get("number"); !ok || got != 10 {
		t.Fatalf("number = %#v, ok=%v", got, ok)
	}
	if _, ok := v.Get("missing"); ok {
		t.Fatal("missing key should not exist")
	}
	if _, ok := v.Get("app.missing"); ok {
		t.Fatal("nested missing key should not exist")
	}

	sub := v.Sub("app")
	if got, ok := sub.Get("name"); !ok || got != "modra" {
		t.Fatalf("sub.name = %#v, ok=%v", got, ok)
	}
	missing := v.Sub("missing.deeper")
	if _, ok := missing.Get("x"); ok {
		t.Fatal("missing sub should be empty")
	}
}

func TestGet(t *testing.T) {
	type adminConfig struct {
		PageSize int    `json:"page_size"`
		Feature  string `json:"feature"`
	}

	v := New(map[string]any{
		"page_size": 20,
		"name":      "admin",
		"enabled":   true,
		"config": map[string]any{
			"page_size": 10,
			"feature":   "x",
		},
	})

	pageSize, err := Get[int](v, "page_size")
	if err != nil || pageSize != 20 {
		t.Fatalf("page_size = %d, %v", pageSize, err)
	}
	name, err := Get[string](v, "name")
	if err != nil || name != "admin" {
		t.Fatalf("name = %q, %v", name, err)
	}
	enabled, err := Get[bool](v, "enabled")
	if err != nil || !enabled {
		t.Fatalf("enabled = %v, %v", enabled, err)
	}
	cfg, err := Get[adminConfig](v, "config")
	if err != nil || cfg.PageSize != 10 || cfg.Feature != "x" {
		t.Fatalf("config = %#v, %v", cfg, err)
	}

	if _, err := Get[int](v, "missing"); !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("missing = %v, want ErrKeyNotFound", err)
	}
	if _, err := Get[time.Duration](v, "name"); err == nil {
		t.Fatal("expected conversion error")
	}
}

func TestMustGet(t *testing.T) {
	v := New(map[string]any{"name": "admin"})
	if got := MustGet[string](v, "name"); got != "admin" {
		t.Fatalf("MustGet = %q", got)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = MustGet[string](v, "missing")
}

func TestDecode(t *testing.T) {
	type adminConfig struct {
		PageSize int `json:"page_size"`
	}

	v := New(map[string]any{"page_size": 10})
	var cfg adminConfig
	if err := Decode(v, &cfg); err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if cfg.PageSize != 10 {
		t.Fatalf("page_size = %d", cfg.PageSize)
	}

	if err := Decode(v, nil); err == nil {
		t.Fatal("nil target should fail")
	}

	v2 := New(map[string]any{"page_size": 10, "unknown": 1})
	if err := Decode(v2, &cfg); err == nil {
		t.Fatal("unknown field should fail")
	}

	var m map[string]any
	if err := Decode(v, &m); err != nil {
		t.Fatalf("map decode: %v", err)
	}
	if m["page_size"] != float64(10) {
		t.Fatalf("map = %#v", m)
	}
}

func TestValidateModuleSection(t *testing.T) {
	valid := New(map[string]any{
		"module":     map[string]any{"page_size": 10},
		"pagination": map[string]any{"default_size": 20},
		"features":   map[string]any{"x": true},
	})
	if err := ValidateModuleSection(valid); err != nil {
		t.Fatalf("valid section: %v", err)
	}

	for _, key := range []string{"database", "session", "app", "http", "auth", "unknown"} {
		bad := New(map[string]any{key: map[string]any{}})
		err := ValidateModuleSection(bad)
		if !errors.Is(err, ErrKeyNotAllowed) {
			t.Fatalf("key %q error = %v, want ErrKeyNotAllowed", key, err)
		}
	}

	if err := ValidateModuleSection(nil); err != nil {
		t.Fatalf("nil view should be valid, got %v", err)
	}
}
