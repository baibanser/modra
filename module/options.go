package module

import (
	"context"
	"reflect"

	"github.com/modra-framework/modra/console"
	"github.com/modra-framework/modra/database/migration"
	"github.com/modra-framework/modra/event"
	"github.com/modra-framework/modra/routing"
	"github.com/modra-framework/modra/web"
)

// Option configures a Module.
type Option func(*Module)

// Prefix sets the module route prefix. An empty prefix makes the module a root
// module.
func Prefix(path string) Option {
	return func(m *Module) { m.prefix = path }
}

// Expose controls whether the module mounts routes.
func Expose(v bool) Option {
	return func(m *Module) { m.exposed = v }
}

// Routes registers the module's routes.
func Routes(fn func(*routing.Router)) Option {
	return func(m *Module) { m.routes = fn }
}

// DependsOn declares module dependencies for boot order and validation.
func DependsOn(names ...string) Option {
	return func(m *Module) { m.dependsOn = append(m.dependsOn, names...) }
}

// Config registers a typed config target. The App decodes
// modules.<name>.module into it during Configure; the constructor captures the
// pointer and reads it in routes/boot.
func Config(target any) Option {
	return func(m *Module) {
		if target == nil {
			return
		}
		v := reflect.ValueOf(target)
		if v.Kind() == reflect.Pointer && v.IsNil() {
			return
		}
		m.configTarget = target
	}
}

// Migrations registers the module's migration sources.
func Migrations(src ...migration.Source) Option {
	return func(m *Module) { m.migrations = append(m.migrations, src...) }
}

// Commands registers console commands owned by the module.
func Commands(cmds ...console.Command) Option {
	return func(m *Module) { m.commands = append(m.commands, cmds...) }
}

// Listeners registers event listeners owned by the module. Listener names must
// be globally unique once the App registers them on its event bus.
func Listeners(ls ...event.Listener) Option {
	return func(m *Module) { m.listeners = append(m.listeners, ls...) }
}

// Boot sets the module boot hook.
func Boot(fn func(context.Context) error) Option {
	return func(m *Module) { m.boot = fn }
}

// Shutdown sets the module shutdown hook.
func Shutdown(fn func(context.Context) error) Option {
	return func(m *Module) { m.shutdown = fn }
}

// Middleware appends middleware applied to all routes in the module.
func Middleware(mw ...web.Middleware) Option {
	return func(m *Module) { m.middleware = append(m.middleware, mw...) }
}
