package main

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/modra-framework/modra"
	"github.com/modra-framework/modra/session"
	"github.com/modra-framework/modra/validation"
	"github.com/modra-framework/modra/view"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(logger); err != nil {
		logger.Error("web exited", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	key, err := sessionKey(logger)
	if err != nil {
		return err
	}
	mgr, err := session.New(session.Config{
		Key:    key,
		Secure: false,
		MaxAge: time.Hour,
	})
	if err != nil {
		return err
	}

	engine, err := view.New("examples/web/views")
	if err != nil {
		return err
	}

	app := modra.New(
		modra.Modules(newModule()),
		modra.Validator(validation.New()),
		modra.Renderer(engine),
		modra.Middleware(mgr.Middleware(), session.CSRFMiddleware()),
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

	if err := app.Boot(ctx); err != nil {
		return err
	}
	return app.RunHTTP(ctx, ":8080")
}

func sessionKey(logger *slog.Logger) ([]byte, error) {
	raw := os.Getenv("SESSION_KEY")
	if raw == "" {
		logger.Warn("SESSION_KEY is not set; using development key")
		return []byte("0123456789abcdef0123456789abcdef"), nil
	}
	if b, err := hex.DecodeString(raw); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.StdEncoding.DecodeString(raw); err == nil && len(b) == 32 {
		return b, nil
	}
	return nil, errors.New("SESSION_KEY must be 32 bytes encoded as hex or base64")
}
