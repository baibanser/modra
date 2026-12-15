package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/baibanser/modra"
	"github.com/baibanser/modra/console"
	"github.com/baibanser/modra/module"
	"github.com/baibanser/modra/routing"
	"github.com/baibanser/modra/web"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	app := modra.New(
		modra.Modules(demoModule()),
		modra.Logger(logger),
	)
	if err := app.RunConsole(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func demoModule() *module.Module {
	return module.New("demo",
		module.Prefix("/demo"),
		module.Routes(func(r *routing.Router) {
			r.Get("/ping", func(c *web.Context) error {
				return c.String(http.StatusOK, "pong")
			}).Name("ping")
		}),
		module.Commands(console.Command{
			Name:        "demo:ping",
			Description: "Print pong",
			Run: func(ctx context.Context, inv *console.Invocation) error {
				_, err := fmt.Fprintln(inv.Out(), "pong")
				return err
			},
		}),
	)
}
