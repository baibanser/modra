package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/baibanser/modra"
	"github.com/baibanser/modra/console"
	"github.com/baibanser/modra/module"
	"github.com/baibanser/modra/routing"
	"github.com/baibanser/modra/web"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	app := modra.New(
		modra.Modules(demoModule()),
		modra.Logger(logger),
	)
	if err := app.RunConsole(context.Background(), os.Args[1:]); err != nil {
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
