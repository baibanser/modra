package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/modra-framework/modra"
	"github.com/modra-framework/modra/database"
	"github.com/modra-framework/modra/database/migration"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(logger); err != nil {
		logger.Error("blog exited", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dsn := os.Getenv("MODRA_DB_DSN")
	if dsn == "" {
		dsn = "postgres://root:root@127.0.0.1:5432/postgres?sslmode=disable"
	}

	db, err := database.Open(ctx, database.Config{DSN: dsn})
	if err != nil {
		return err
	}
	defer db.Close()

	app := modra.New(
		modra.Modules(newModule(db)),
		modra.Logger(logger),
	)
	if err := app.Configure(ctx); err != nil {
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = app.Shutdown(shutdownCtx)
	}()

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
