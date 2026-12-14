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

// Funcs sets template functions.
func Funcs(funcs template.FuncMap) Option {
	return func(e *Engine) { e.funcs = funcs }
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
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("view: root %q: %w", root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("view: root %q is not a directory", root)
	}

	e := &Engine{
		root:   root,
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

	if _, err := os.Stat(layoutPath); err != nil {
		return nil, fmt.Errorf("view: layout %q: %w", layoutPath, err)
	}
	if _, err := os.Stat(pagePath); err != nil {
		return nil, fmt.Errorf("view: page %q: %w", pagePath, err)
	}

	tmpl := template.New("layout").Funcs(e.funcs)
	if _, err := tmpl.ParseFiles(layoutPath); err != nil {
		return nil, fmt.Errorf("view: parse layout %q: %w", layoutPath, err)
	}

	partials, _ := filepath.Glob(filepath.Join(e.root, "partials", "*.html"))
	for _, partial := range partials {
		if _, err := tmpl.ParseFiles(partial); err != nil {
			return nil, fmt.Errorf("view: parse partial %q: %w", partial, err)
		}
	}

	if _, err := tmpl.ParseFiles(pagePath); err != nil {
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
