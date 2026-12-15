package view

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Data is the template data map.
type Data map[string]any

// Engine renders html/template pages with a shared layout.
type Engine struct {
	root   string
	layout string
	funcs  template.FuncMap
	dev    bool

	mu    sync.RWMutex
	cache map[string]*template.Template
}

// Option configures an Engine.
type Option func(*Engine)

// Layout sets the layout template name relative to root (default
// "layouts/app").
func Layout(name string) Option {
	return func(e *Engine) { e.layout = name }
}

// Funcs sets template functions. The map is copied so later caller mutations do
// not race with template execution.
func Funcs(funcs template.FuncMap) Option {
	return func(e *Engine) {
		copied := make(template.FuncMap, len(funcs))
		for name, fn := range funcs {
			copied[name] = fn
		}
		e.funcs = copied
	}
}

// Dev disables template caching.
func Dev(enabled bool) Option {
	return func(e *Engine) { e.dev = enabled }
}

// New creates an Engine rooted at root.
func New(root string, opts ...Option) (*Engine, error) {
	if root == "" {
		return nil, fmt.Errorf("view: empty root")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("view: root %q: %w", root, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("view: root %q: %w", root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("view: root %q is not a directory", root)
	}
	resolvedRoot, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("view: root %q: %w", root, err)
	}

	e := &Engine{
		root:   resolvedRoot,
		layout: "layouts/app",
		funcs:  make(template.FuncMap),
		cache:  make(map[string]*template.Template),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(e)
		}
	}
	if e.layout == "" {
		e.layout = "layouts/app"
	}
	return e, nil
}

// Render renders name with data.
func (e *Engine) Render(ctx context.Context, name string, data any) ([]byte, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	tmpl, err := e.template(name)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "layout", data); err != nil {
		return nil, fmt.Errorf("view: render %q: %w", name, err)
	}
	return buf.Bytes(), nil
}

func (e *Engine) template(name string) (*template.Template, error) {
	clean, err := cleanName(name)
	if err != nil {
		return nil, err
	}

	if !e.dev {
		e.mu.RLock()
		tmpl := e.cache[clean]
		e.mu.RUnlock()
		if tmpl != nil {
			return tmpl, nil
		}
	}

	tmpl, err := e.load(clean)
	if err != nil {
		return nil, err
	}

	if !e.dev {
		e.mu.Lock()
		e.cache[clean] = tmpl
		e.mu.Unlock()
	}
	return tmpl, nil
}

func (e *Engine) load(name string) (*template.Template, error) {
	pagePath := filepath.Join(e.root, filepath.FromSlash(name)+".html")
	layoutPath := filepath.Join(e.root, filepath.FromSlash(e.layout)+".html")

	layoutResolved, err := resolveWithinRoot(e.root, layoutPath)
	if err != nil {
		return nil, fmt.Errorf("view: layout %q: %w", layoutPath, err)
	}
	pageResolved, err := resolveWithinRoot(e.root, pagePath)
	if err != nil {
		return nil, fmt.Errorf("view: page %q: %w", pagePath, err)
	}

	tmpl := template.New("layout").Option("missingkey=error").Funcs(e.funcs)
	if _, err := tmpl.ParseFiles(layoutResolved); err != nil {
		return nil, fmt.Errorf("view: parse layout %q: %w", layoutPath, err)
	}

	partials, _ := filepath.Glob(filepath.Join(e.root, "partials", "*.html"))
	for _, partial := range partials {
		resolved, err := resolveWithinRoot(e.root, partial)
		if err != nil {
			return nil, fmt.Errorf("view: partial %q: %w", partial, err)
		}
		if _, err := tmpl.ParseFiles(resolved); err != nil {
			return nil, fmt.Errorf("view: parse partial %q: %w", partial, err)
		}
	}

	if _, err := tmpl.ParseFiles(pageResolved); err != nil {
		return nil, fmt.Errorf("view: parse page %q: %w", pagePath, err)
	}
	if tmpl.Lookup("layout") == nil {
		return nil, fmt.Errorf("view: layout %q does not define \"layout\"", layoutPath)
	}
	if tmpl.Lookup("content") == nil {
		return nil, fmt.Errorf("view: page %q does not define \"content\"", pagePath)
	}
	return tmpl, nil
}

func resolveWithinRoot(root, path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("view: path %q escapes root", path)
	}
	return resolved, nil
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("view: empty template name")
	}
	name = strings.TrimPrefix(name, "/")
	name = strings.TrimSuffix(name, ".html")
	if name == "" || strings.Contains(name, "..") {
		return "", fmt.Errorf("view: invalid template name %q", name)
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(name)))
	if clean == "." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("view: invalid template name %q", name)
	}
	return clean, nil
}
