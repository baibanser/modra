package storage_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baibanser/modra/storage"
)

func newLocal(t *testing.T, opts ...storage.LocalOption) (*storage.Local, string) {
	t.Helper()
	root := t.TempDir()
	disk, err := storage.NewLocal(root, opts...)
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	t.Cleanup(func() {
		if err := disk.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return disk, root
}

func TestLocalCRUD(t *testing.T) {
	ctx := context.Background()
	disk, root := newLocal(t)

	if ok, err := disk.Exists(ctx, "avatars/user.png"); err != nil || ok {
		t.Fatalf("Exists missing = %v, %v", ok, err)
	}
	if _, err := disk.Get(ctx, "avatars/user.png"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("Get missing err = %v", err)
	}
	if err := disk.Delete(ctx, "avatars/user.png"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("Delete missing err = %v", err)
	}

	if err := disk.Put(ctx, "avatars/user.png", strings.NewReader("first")); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if ok, err := disk.Exists(ctx, "avatars/user.png"); err != nil || !ok {
		t.Fatalf("Exists = %v, %v", ok, err)
	}
	// Parent directories are created, but Exists only reports files.
	if ok, err := disk.Exists(ctx, "avatars"); err != nil || ok {
		t.Fatalf("Exists(dir) = %v, %v", ok, err)
	}

	r, err := disk.Get(ctx, "avatars/user.png")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	data, err := io.ReadAll(r)
	_ = r.Close()
	if err != nil || string(data) != "first" {
		t.Fatalf("Get data = %q, %v", data, err)
	}

	if err := disk.Put(ctx, "avatars/user.png", strings.NewReader("second")); err != nil {
		t.Fatalf("overwrite Put: %v", err)
	}
	r, err = disk.Get(ctx, "avatars/user.png")
	if err != nil {
		t.Fatalf("Get after overwrite: %v", err)
	}
	data, _ = io.ReadAll(r)
	_ = r.Close()
	if string(data) != "second" {
		t.Fatalf("overwrite data = %q", data)
	}

	// Verify the file landed under the root and no temp files remain.
	onDisk, err := os.ReadFile(filepath.Join(root, "avatars", "user.png"))
	if err != nil || string(onDisk) != "second" {
		t.Fatalf("on disk = %q, %v", onDisk, err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "avatars"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("unexpected files in avatars: %d", len(entries))
	}

	if err := disk.Delete(ctx, "avatars/user.png"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if ok, _ := disk.Exists(ctx, "avatars/user.png"); ok {
		t.Fatal("file still exists after Delete")
	}
}

func TestLocalBinaryAndLargeFile(t *testing.T) {
	ctx := context.Background()
	disk, _ := newLocal(t)

	payload := bytes.Repeat([]byte{0x00, 0x01, 0xfe, 0xff}, 64*1024)
	if err := disk.Put(ctx, "blob/data.bin", bytes.NewReader(payload)); err != nil {
		t.Fatalf("Put: %v", err)
	}
	r, err := disk.Get(ctx, "blob/data.bin")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	got, err := io.ReadAll(r)
	_ = r.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("round trip mismatch: got %d bytes, want %d", len(got), len(payload))
	}
}

func TestLocalPathValidation(t *testing.T) {
	ctx := context.Background()
	disk, root := newLocal(t)
	bad := []string{
		"",
		"/etc/passwd",
		"../outside.txt",
		"a/../../outside.txt",
		"a/",
		`a\b.txt`,
		"dir/",
		"a\x00b",
		".modra-temp.tmp",
		"dir/.modra-nested.tmp",
	}
	for _, p := range bad {
		if err := disk.Put(ctx, p, strings.NewReader("x")); !errors.Is(err, storage.ErrInvalidPath) {
			t.Errorf("Put(%q) err = %v, want ErrInvalidPath", p, err)
		}
		if _, err := disk.Get(ctx, p); !errors.Is(err, storage.ErrInvalidPath) {
			t.Errorf("Get(%q) err = %v, want ErrInvalidPath", p, err)
		}
		if err := disk.Delete(ctx, p); !errors.Is(err, storage.ErrInvalidPath) {
			t.Errorf("Delete(%q) err = %v, want ErrInvalidPath", p, err)
		}
		if _, err := disk.Exists(ctx, p); !errors.Is(err, storage.ErrInvalidPath) {
			t.Errorf("Exists(%q) err = %v, want ErrInvalidPath", p, err)
		}
		if url := disk.URL(p); url != "" {
			t.Errorf("URL(%q) = %q, want empty", p, url)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "outside.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("traversal wrote outside root: %v", err)
	}
}

func TestLocalRejectsSymlinkEscape(t *testing.T) {
	ctx := context.Background()
	disk, root := newLocal(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}

	if err := disk.Put(ctx, "link/evil.txt", strings.NewReader("x")); err == nil {
		t.Fatal("Put through escaping symlink succeeded")
	}
	if _, err := os.Stat(filepath.Join(outside, "evil.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file escaped root: %v", err)
	}
	if _, err := disk.Get(ctx, "link/evil.txt"); err == nil {
		t.Fatal("Get through escaping symlink succeeded")
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := disk.Get(ctx, "link/secret.txt"); err == nil {
		t.Fatal("Get through escaping symlink read outside file")
	}
	if err := disk.Delete(ctx, "link/secret.txt"); err == nil {
		t.Fatal("Delete through escaping symlink succeeded")
	}
	if _, err := os.Stat(filepath.Join(outside, "secret.txt")); err != nil {
		t.Fatalf("outside file was affected: %v", err)
	}
}

func TestLocalURL(t *testing.T) {
	disk, _ := newLocal(t)
	cases := map[string]string{
		"avatars/user.png":   "/avatars/user.png",
		"avatars/user 1.png": "/avatars/user%201.png",
		"a/b?c=d#e.png":      "/a/b%3Fc=d%23e.png",
		"../secret":          "",
		"":                   "",
	}
	for in, want := range cases {
		if got := disk.URL(in); got != want {
			t.Errorf("URL(%q) = %q, want %q", in, got, want)
		}
	}

	base, _ := newLocal(t, storage.WithBaseURL("/uploads/"))
	if got := base.URL("avatars/user.png"); got != "/uploads/avatars/user.png" {
		t.Fatalf("base URL = %q", got)
	}
	cdn, _ := newLocal(t, storage.WithBaseURL("https://cdn.example.com/files"))
	if got := cdn.URL("avatars/user.png"); got != "https://cdn.example.com/files/avatars/user.png" {
		t.Fatalf("cdn URL = %q", got)
	}
}

func TestLocalContextAndClosed(t *testing.T) {
	ctx := context.Background()
	disk, root := newLocal(t)

	if err := disk.Put(ctx, "file.txt", nil); !errors.Is(err, storage.ErrNilReader) {
		t.Fatalf("Put(nil reader) err = %v", err)
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := disk.Put(canceled, "file.txt", strings.NewReader("x")); !errors.Is(err, context.Canceled) {
		t.Fatalf("Put canceled err = %v", err)
	}
	if _, err := disk.Get(canceled, "file.txt"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Get canceled err = %v", err)
	}
	if err := disk.Delete(canceled, "file.txt"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Delete canceled err = %v", err)
	}
	if _, err := disk.Exists(canceled, "file.txt"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Exists canceled err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "file.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("canceled Put created a file: %v", err)
	}

	if err := disk.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := disk.Put(ctx, "file.txt", strings.NewReader("x")); err == nil {
		t.Fatal("Put after Close succeeded")
	}
	if _, err := disk.Get(ctx, "file.txt"); err == nil {
		t.Fatal("Get after Close succeeded")
	}
	if got := disk.URL("a b.png"); got != "/a%20b.png" {
		t.Fatalf("URL after Close = %q", got)
	}
}

func ExampleNewLocal() {
	dir, _ := os.MkdirTemp("", "modra-storage-example")
	defer os.RemoveAll(dir)

	disk, _ := storage.NewLocal(dir, storage.WithBaseURL("/uploads"))
	defer disk.Close()

	ctx := context.Background()
	_ = disk.Put(ctx, "avatars/user.png", strings.NewReader("png"))
	r, _ := disk.Get(ctx, "avatars/user.png")
	data, _ := io.ReadAll(r)
	_ = r.Close()
	fmt.Println(string(data), disk.URL("avatars/user.png"))
	// Output: png /uploads/avatars/user.png
}
