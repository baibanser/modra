package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/modra-framework/modra"
	"github.com/modra-framework/modra/module"
	"github.com/modra-framework/modra/routing"
	"github.com/modra-framework/modra/web"
)

type echoInput struct {
	Message string `json:"message"`
}

func newModule() *module.Module {
	return module.New("web",
		module.Prefix(""),
		module.Routes(func(r *routing.Router) {
			r.Get("/", home).Name("home")
			r.Get("/hello/{name}", hello).Name("hello")
			r.Post("/echo", echo).Name("echo")
		}),
	)
}

func home(c *web.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"message": "Hello, Modra"})
}

func hello(c *web.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"message": "Hello, " + c.Param("name")})
}

func echo(c *web.Context) error {
	var in echoInput
	if err := c.BindJSON(&in); err != nil {
		return err
	}
	if in.Message == "" {
		return web.Errorf(http.StatusUnprocessableEntity, "validation_failed", "message is required")
	}
	return c.JSON(http.StatusOK, in)
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	app := modra.New(
		modra.Modules(newModule()),
		modra.Logger(logger),
	)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := app.Configure(ctx); err != nil {
		logger.Error("configure failed", "error", err)
		os.Exit(1)
	}
	if err := app.Boot(ctx); err != nil {
		logger.Error("boot failed", "error", err)
		os.Exit(1)
	}
	if err := app.RunHTTP(ctx, ":8080"); err != nil {
		logger.Error("run failed", "error", err)
		os.Exit(1)
	}
}
