package testkit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/modra-framework/modra"
	"github.com/modra-framework/modra/config"
	"github.com/modra-framework/modra/database"
	"github.com/modra-framework/modra/module"
)

type appConfig struct {
	modules    []*module.Module
	cfg        *config.View
	appOptions []modra.Option
}

// Option configures a test App.
type Option func(*appConfig)

// WithModules adds modules to the test App.
func WithModules(mods ...*module.Module) Option {
	return func(c *appConfig) {
		c.modules = append(c.modules, mods...)
	}
}

// WithConfig sets the App configuration view.
func WithConfig(v *config.View) Option {
	return func(c *appConfig) {
		if v != nil {
			c.cfg = v
		}
	}
}

// WithAppOptions appends raw modra options, used for middleware, validators,
// renderers, or custom App configuration.
func WithAppOptions(opts ...modra.Option) Option {
	return func(c *appConfig) {
		c.appOptions = append(c.appOptions, opts...)
	}
}

// NewApp creates, configures, and boots an isolated App for a test. The App is
// shut down automatically via t.Cleanup.
func NewApp(t *testing.T, opts ...Option) *modra.App {
	t.Helper()

	cfg := &appConfig{}
	for _, opt := range opts {
		if opt != nil {
			opt(cfg)
		}
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	appOpts := []modra.Option{
		modra.Modules(cfg.modules...),
		modra.Config(cfg.cfg),
		modra.Logger(logger),
	}
	appOpts = append(appOpts, cfg.appOptions...)
	app := modra.New(appOpts...)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := app.Configure(ctx); err != nil {
		cancel()
		t.Fatalf("testkit: configure: %v", err)
	}
	if err := app.Boot(ctx); err != nil {
		cancel()
		t.Fatalf("testkit: boot: %v", err)
	}
	cancel()

	t.Cleanup(func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := app.Shutdown(shutdownCtx); err != nil {
			t.Errorf("testkit: shutdown: %v", err)
		}
	})

	return app
}

// NewDB opens a PostgreSQL DB scoped to a unique schema for a test. It skips
// the test when MODRA_TEST_DSN is not set. The schema is dropped and the pool
// closed via t.Cleanup.
func NewDB(t *testing.T) *database.DB {
	t.Helper()

	dsn := os.Getenv("MODRA_TEST_DSN")
	if dsn == "" {
		t.Skip("testkit: MODRA_TEST_DSN is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	schema := "modra_test_" + randomSuffix()
	base, err := database.Open(ctx, database.Config{DSN: dsn})
	if err != nil {
		t.Fatalf("testkit: open base DB: %v", err)
	}
	if _, err := base.Exec(ctx, `CREATE SCHEMA "`+schema+`"`); err != nil {
		base.Close()
		t.Fatalf("testkit: create schema: %v", err)
	}

	scoped, err := database.Open(ctx, database.Config{DSN: dsn, SearchPath: schema})
	if err != nil {
		_, _ = base.Exec(ctx, `DROP SCHEMA "`+schema+`" CASCADE`)
		base.Close()
		t.Fatalf("testkit: open scoped DB: %v", err)
	}

	t.Cleanup(func() {
		scoped.Close()
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := base.Exec(cleanupCtx, `DROP SCHEMA "`+schema+`" CASCADE`); err != nil {
			t.Errorf("testkit: drop schema: %v", err)
		}
		base.Close()
	})

	return scoped
}

func randomSuffix() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b[:])
}
