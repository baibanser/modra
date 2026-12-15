package modra_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/baibanser/modra"
	"github.com/baibanser/modra/console"
	"github.com/baibanser/modra/module"
)

func testConsoleCommand(name string) console.Command {
	return console.Command{
		Name:        name,
		Description: "test command",
		Run: func(ctx context.Context, inv *console.Invocation) error {
			_, err := io.WriteString(inv.Out(), "ran "+name)
			return err
		},
	}
}

func TestRunConsoleModuleCommand(t *testing.T) {
	ctx := context.Background()
	var out bytes.Buffer
	var ran, booted bool
	cmd := console.Command{
		Name:      "demo:hello",
		Arguments: []console.Argument{{Name: "name", Required: true}},
		Run: func(ctx context.Context, inv *console.Invocation) error {
			ran = true
			_, err := fmt.Fprintf(inv.Out(), "hello %s", inv.Arg("name"))
			return err
		},
	}
	m := module.New("demo",
		module.Prefix("/demo"),
		module.Commands(cmd),
		module.Boot(func(context.Context) error {
			booted = true
			return nil
		}),
	)
	app := modra.New(
		modra.Modules(m),
		modra.ConsoleOutput(&out),
		modra.Logger(discardLogger()),
	)
	if err := app.RunConsole(ctx, []string{"demo:hello", "modra"}); err != nil {
		t.Fatalf("RunConsole: %v", err)
	}
	if !ran || out.String() != "hello modra" {
		t.Fatalf("ran=%v out=%q", ran, out.String())
	}
	if app.State() != modra.StateConfigured {
		t.Fatalf("state = %s, want configured (no boot)", app.State())
	}
	if booted {
		t.Fatal("Boot should not run for a command without RequiresBoot")
	}
}

func TestRunConsoleRequiresBoot(t *testing.T) {
	ctx := context.Background()
	var out bytes.Buffer
	var booted bool
	cmd := console.Command{
		Name:         "demo:booted",
		RequiresBoot: true,
		Run: func(ctx context.Context, inv *console.Invocation) error {
			_, err := io.WriteString(inv.Out(), "done")
			return err
		},
	}
	cmdWithOption := console.Command{
		Name:         "demo:option",
		RequiresBoot: true,
		Options: []console.Option{
			{Name: "out", Kind: console.OptionString},
		},
		Run: func(ctx context.Context, inv *console.Invocation) error {
			_, err := io.WriteString(inv.Out(), "out="+inv.Option("out"))
			return err
		},
	}
	m := module.New("demo",
		module.Commands(cmd, cmdWithOption),
		module.Boot(func(context.Context) error {
			booted = true
			return nil
		}),
	)

	app := modra.New(modra.Modules(m), modra.ConsoleOutput(&out), modra.Logger(discardLogger()))
	if err := app.RunConsole(ctx, []string{"demo:booted"}); err != nil {
		t.Fatalf("RunConsole: %v", err)
	}
	if !booted || app.State() != modra.StateReady || out.String() != "done" {
		t.Fatalf("booted=%v state=%s out=%q", booted, app.State(), out.String())
	}

	// --help must not trigger Boot.
	out.Reset()
	booted = false
	helpApp := modra.New(modra.Modules(m), modra.ConsoleOutput(&out), modra.Logger(discardLogger()))
	if err := helpApp.RunConsole(ctx, []string{"demo:booted", "--help"}); err != nil {
		t.Fatalf("help: %v", err)
	}
	if booted {
		t.Fatal("--help triggered Boot")
	}
	if !strings.Contains(out.String(), "Usage: demo:booted") {
		t.Fatalf("help output = %q", out.String())
	}

	// --help consumed as an option value is not a help flag.
	out.Reset()
	booted = false
	optionApp := modra.New(modra.Modules(m), modra.ConsoleOutput(&out), modra.Logger(discardLogger()))
	if err := optionApp.RunConsole(ctx, []string{"demo:option", "--out", "--help"}); err != nil {
		t.Fatalf("option command: %v", err)
	}
	if !booted || out.String() != "out=--help" {
		t.Fatalf("booted=%v out=%q", booted, out.String())
	}
	// Module reuse across apps is supported as long as commands are stateless.
}

func TestRunConsoleHelpAndErrors(t *testing.T) {
	ctx := context.Background()
	var out bytes.Buffer
	m := module.New("demo", module.Commands(testConsoleCommand("demo:hello")))
	app := modra.New(modra.Modules(m), modra.ConsoleOutput(&out), modra.Logger(discardLogger()))

	if err := app.RunConsole(ctx, nil); err != nil {
		t.Fatalf("empty args: %v", err)
	}
	if !strings.Contains(out.String(), "Commands:") || !strings.Contains(out.String(), "demo:hello") {
		t.Fatalf("command list = %q", out.String())
	}

	out.Reset()
	if err := app.RunConsole(ctx, []string{"help", "demo:hello"}); err != nil {
		t.Fatalf("help command: %v", err)
	}
	if !strings.Contains(out.String(), "Usage: demo:hello") {
		t.Fatalf("help output = %q", out.String())
	}

	if err := app.RunConsole(ctx, []string{"help", "missing"}); err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("help missing err = %v", err)
	}
	if err := app.RunConsole(ctx, []string{"missing"}); err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("missing err = %v", err)
	}
}

func TestRunConsoleDuplicateCommand(t *testing.T) {
	cmd := testConsoleCommand("dup:run")
	app := modra.New(
		modra.Modules(
			module.New("one", module.Commands(cmd)),
			module.New("two", module.Commands(cmd)),
		),
		modra.ConsoleOutput(&bytes.Buffer{}),
		modra.Logger(discardLogger()),
	)
	err := app.RunConsole(context.Background(), []string{"dup:run"})
	if err == nil || !strings.Contains(err.Error(), "duplicate command") {
		t.Fatalf("duplicate command err = %v", err)
	}
	if app.State() != modra.StateFailed {
		t.Fatalf("state = %s, want failed", app.State())
	}
}

func TestRunConsoleRejectsStoppedApp(t *testing.T) {
	ctx := context.Background()
	app := modra.New(modra.ConsoleOutput(&bytes.Buffer{}), modra.Logger(discardLogger()))
	if err := app.Configure(ctx); err != nil {
		t.Fatal(err)
	}
	if err := app.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if err := app.RunConsole(ctx, []string{"help"}); err == nil || !errors.Is(err, modra.ErrInvalidState) {
		t.Fatalf("RunConsole after shutdown = %v, want ErrInvalidState", err)
	}
}
