package main

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/baibanser/modra"
	"github.com/baibanser/modra/session"
	"github.com/baibanser/modra/validation"
	"github.com/baibanser/modra/view"
	"github.com/baibanser/modra/web"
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

	key, err := sessionKey()
	if err != nil {
		return err
	}
	mgr, err := session.New(session.Config{
		Key:    key,
		Secure: sessionSecure(),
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
		modra.Middleware(web.SecurityHeaders(), mgr.Middleware(), session.CSRFMiddleware()),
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

func sessionKey() ([]byte, error) {
	raw := os.Getenv("SESSION_KEY")
	if raw == "" {
		return nil, errors.New("SESSION_KEY is not set; generate one with: openssl rand -hex 32")
	}
	if b, err := hex.DecodeString(raw); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.StdEncoding.DecodeString(raw); err == nil && len(b) == 32 {
		return b, nil
	}
	return nil, errors.New("SESSION_KEY must be 32 bytes encoded as hex or base64")
}

func sessionSecure() bool {
	raw := strings.TrimSpace(os.Getenv("SESSION_SECURE"))
	if raw == "" {
		return false
	}
	enabled, err := strconv.ParseBool(raw)
	return err == nil && enabled
}
