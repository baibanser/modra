package module

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/modra-framework/modra/console"
	"github.com/modra-framework/modra/database/migration"
	"github.com/modra-framework/modra/event"
	"github.com/modra-framework/modra/routing"
	"github.com/modra-framework/modra/web"
)

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

var reservedNames = map[string]bool{
	"common":   true,
	"internal": true,
	"health":   true,
	"modra":    true,
	"_":        true,
}

// Module is an application module: a business boundary with routes,
// middleware, and boot/shutdown hooks.
type Module struct {
	name       string
	prefix     string
	exposed    bool
	dependsOn  []string
	middleware []web.Middleware
	routes     func(*routing.Router)
	migrations []migration.Source
	commands   []console.Command
	listeners  []event.Listener
	boot       func(context.Context) error
	shutdown   func(context.Context) error

	configTarget any

	err error
}

// New creates a module. It does not perform I/O; validation errors are
// reported by Validate.
func New(name string, opts ...Option) *Module {
	m := &Module{
		name:    name,
		prefix:  "/" + name,
		exposed: true,
	}
	for _, opt := range opts {
		opt(m)
	}
	if err := m.validate(); err != nil {
		m.err = err
	}
	return m
}

func (m *Module) validate() error {
	if !namePattern.MatchString(m.name) {
		return fmt.Errorf("invalid module name %q", m.name)
	}
	if reservedNames[m.name] {
		return fmt.Errorf("reserved module name %q", m.name)
	}
	if m.prefix != "" {
		if !strings.HasPrefix(m.prefix, "/") {
			return fmt.Errorf("module %q prefix %q must start with /", m.name, m.prefix)
		}
		if m.prefix == "/" {
			return fmt.Errorf("module %q prefix must be empty for a root module", m.name)
		}
		if strings.HasSuffix(m.prefix, "/") {
			return fmt.Errorf("module %q prefix %q must not end with /", m.name, m.prefix)
		}
		if strings.Contains(m.prefix, "..") || strings.Contains(m.prefix, "//") || strings.ContainsAny(m.prefix, "{}*") {
			return fmt.Errorf("module %q prefix %q is invalid", m.name, m.prefix)
		}
	}
	for _, dep := range m.dependsOn {
		if !namePattern.MatchString(dep) {
			return fmt.Errorf("module %q has invalid dependency %q", m.name, dep)
		}
	}
	seenCommands := make(map[string]bool, len(m.commands))
	for _, cmd := range m.commands {
		if err := cmd.Validate(); err != nil {
			return fmt.Errorf("module %q command: %w", m.name, err)
		}
		if seenCommands[cmd.Name] {
			return fmt.Errorf("module %q has duplicate command %q", m.name, cmd.Name)
		}
		seenCommands[cmd.Name] = true
	}
	seenListeners := make(map[string]bool, len(m.listeners))
	for _, listener := range m.listeners {
		if err := listener.Validate(); err != nil {
			return fmt.Errorf("module %q listener: %w", m.name, err)
		}
		if seenListeners[listener.Name()] {
			return fmt.Errorf("module %q has duplicate listener %q", m.name, listener.Name())
		}
		seenListeners[listener.Name()] = true
	}
	return nil
}

// Validate returns the module's construction/validation error.
func (m *Module) Validate() error { return m.err }

// Name returns the module name.
func (m *Module) Name() string { return m.name }

// Prefix returns the module route prefix. An empty prefix means root module.
func (m *Module) Prefix() string { return m.prefix }

// Exposed reports whether the module mounts routes.
func (m *Module) Exposed() bool { return m.exposed }

// DependsOn returns a copy of the module's dependencies.
func (m *Module) DependsOn() []string {
	out := make([]string, len(m.dependsOn))
	copy(out, m.dependsOn)
	return out
}

// ConfigTarget returns the module config target set by module.Config. It is
// filled by the App during Configure.
func (m *Module) ConfigTarget() any { return m.configTarget }

// Commands returns a copy of the module's console commands.
func (m *Module) Commands() []console.Command {
	out := make([]console.Command, len(m.commands))
	copy(out, m.commands)
	return out
}

// Listeners returns a copy of the module's event listeners.
func (m *Module) Listeners() []event.Listener {
	out := make([]event.Listener, len(m.listeners))
	copy(out, m.listeners)
	return out
}

// MigrationSources returns a copy of the module's migration sources.
func (m *Module) MigrationSources() []migration.Source {
	out := make([]migration.Source, len(m.migrations))
	for i, src := range m.migrations {
		out[i] = migration.Source{
			Module:     src.Module,
			Migrations: append([]migration.Migration(nil), src.Migrations...),
		}
	}
	return out
}

// Mount registers the module's routes under its prefix and middleware.
func (m *Module) Mount(root *routing.Router) {
	if !m.exposed || m.routes == nil {
		return
	}
	scoped := root.Scope(m.prefix, m.name, m.middleware...)
	m.routes(scoped)
}

// Boot runs the module boot hook.
func (m *Module) Boot(ctx context.Context) error {
	if m.boot == nil {
		return nil
	}
	return m.boot(ctx)
}

// Shutdown runs the module shutdown hook.
func (m *Module) Shutdown(ctx context.Context) error {
	if m.shutdown == nil {
		return nil
	}
	return m.shutdown(ctx)
}
