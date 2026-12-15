package view

import (
	"context"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baibanser/modra/web"
)

var _ web.Renderer = (*Engine)(nil)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func setupView(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "layouts", "app.html"),
		`{{define "layout"}}<html><body>{{template "content" .}}</body></html>{{end}}`)
	writeFile(t, filepath.Join(root, "partials", "flash.html"),
		`{{define "partials/flash"}}<div class="flash">{{.}}</div>{{end}}`)
	writeFile(t, filepath.Join(root, "login.html"),
		`{{define "content"}}<h1>{{.Title}}</h1><p>{{.Body}}</p>{{end}}`)
	writeFile(t, filepath.Join(root, "dashboard.html"),
		`{{define "content"}}{{template "partials/flash" .Message}}<h1>{{.Title}}</h1>{{end}}`)
	return root
}

func TestRenderLayoutPartialAndEscape(t *testing.T) {
	root := setupView(t)
	engine, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	data, err := engine.Render(context.Background(), "login", Data{
		"Title": "Login",
		"Body":  `<script>alert(1)</script>`,
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	body := string(data)
	if !strings.Contains(body, "<h1>Login</h1>") {
		t.Fatalf("body = %q", body)
	}
	if strings.Contains(body, "<script>") || !strings.Contains(body, "&lt;script&gt;") {
		t.Fatalf("expected escaped script, body = %q", body)
	}

	data, err = engine.Render(context.Background(), "dashboard", Data{"Title": "Dashboard", "Message": "hi"})
	if err != nil {
		t.Fatalf("dashboard: %v", err)
	}
	if !strings.Contains(string(data), `class="flash"`) {
		t.Fatalf("partial missing: %q", data)
	}
}

func TestDevReload(t *testing.T) {
	root := setupView(t)
	engine, err := New(root, Dev(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Render(context.Background(), "login", Data{"Title": "one", "Body": "body"}); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "login.html"), `{{define "content"}}<h1>{{.Title}}2</h1>{{end}}`)
	data, err := engine.Render(context.Background(), "login", Data{"Title": "one"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "one2") {
		t.Fatalf("body = %q", data)
	}
}

func TestViewErrors(t *testing.T) {
	root := setupView(t)
	engine, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Render(context.Background(), "missing", nil); err == nil {
		t.Fatal("missing page should fail")
	}
	if _, err := engine.Render(context.Background(), "../login", nil); err == nil {
		t.Fatal("path traversal should fail")
	}

	badRoot := t.TempDir()
	writeFile(t, filepath.Join(badRoot, "layouts", "app.html"), `{{define "layout"}}x{{end}}`)
	writeFile(t, filepath.Join(badRoot, "page.html"), `no content`)
	bad, err := New(badRoot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bad.Render(context.Background(), "page", nil); err == nil || !strings.Contains(err.Error(), "content") {
		t.Fatalf("error = %v, want content error", err)
	}
}

func TestFuncsCopyMissingKeyAndSymlinkEscape(t *testing.T) {
	root := setupView(t)
	funcs := template.FuncMap{
		"greet": func(name string) string { return "hi " + name },
	}
	engine, err := New(root, Funcs(funcs))
	if err != nil {
		t.Fatal(err)
	}
	funcs["greet"] = func(string) string { return "mutated" }
	writeFile(t, filepath.Join(root, "greet.html"), `{{define "content"}}{{greet .Name}}{{end}}`)
	data, err := engine.Render(context.Background(), "greet", Data{"Name": "modra"})
	if err != nil {
		t.Fatalf("Render greet: %v", err)
	}
	if !strings.Contains(string(data), "hi modra") || strings.Contains(string(data), "mutated") {
		t.Fatalf("body = %q", data)
	}

	writeFile(t, filepath.Join(root, "missingkey.html"), `{{define "content"}}{{.Missing}}{{end}}`)
	if _, err := engine.Render(context.Background(), "missingkey", Data{}); err == nil {
		t.Fatal("missing key did not return an error")
	}

	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "outside.html")
	if err := os.WriteFile(outside, []byte(`{{define "content"}}<p>outside</p>{{end}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape.html")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if _, err := engine.Render(context.Background(), "escape", nil); err == nil || !strings.Contains(err.Error(), "escapes root") {
		t.Fatalf("symlink escape err = %v, want escapes root", err)
	}
}
