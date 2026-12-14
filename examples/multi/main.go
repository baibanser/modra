package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/baibanser/modra"
	"github.com/baibanser/modra/config"
	"github.com/baibanser/modra/database"
	"github.com/baibanser/modra/database/migration"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(logger); err != nil {
		logger.Error("multi exited", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dsn := os.Getenv("MODRA_DB_DSN")
	if dsn == "" {
		dsn = "postgres://root:root@127.0.0.1:5432/postgres?sslmode=disable" //nolint:gosec // local development default; override with MODRA_DB_DSN.
	}

	db, err := database.Open(ctx, database.Config{DSN: dsn})
	if err != nil {
		return err
	}

	cfg := config.New(map[string]any{
		"modules": map[string]any{
			"admin": map[string]any{
				"module": map[string]any{"page_size": 10},
			},
			"api": map[string]any{
				"module": map[string]any{"version": "v1"},
			},
		},
	})

	app := modra.New(
		modra.Modules(newAdminModule(db), newAPIModule(db)),
		modra.Config(cfg),
		modra.DB("", db),
		modra.Logger(logger),
	)
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = app.Shutdown(shutdownCtx)
	}()

	if err := app.Configure(ctx); err != nil {
		return err
	}

	var sources []migration.Source
	for _, m := range app.Modules() {
		sources = append(sources, m.MigrationSources()...)
	}
	if err := migration.NewRunner(db).Up(ctx, sources...); err != nil {
		return err
	}

	if err := app.Boot(ctx); err != nil {
		return err
	}
	return app.RunHTTP(ctx, ":8080")
}
