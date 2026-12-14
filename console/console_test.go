package console_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/modra-framework/modra/console"
)

func validCommand() console.Command {
	return console.Command{
		Name:        "demo:run",
		Description: "run a demo",
		Arguments: []console.Argument{
			{Name: "target", Required: true, Description: "target name"},
			{Name: "extra", Description: "optional extra"},
		},
		Options: []console.Option{
			{Name: "json", Kind: console.OptionBool, Description: "json output"},
			{Name: "force", Kind: console.OptionBool, Default: "true"},
			{Name: "module", Kind: console.OptionString, Default: "all"},
			{Name: "out", Kind: console.OptionString},
		},
		Run: func(ctx context.Context, inv *console.Invocation) error {
			_, err := fmt.Fprintf(inv.Out(), "%s|%s|%s|%t|%t|%s",
				inv.Arg("target"), inv.Arg("extra"), inv.Option("module"), inv.Bool("json"), inv.Bool("force"), inv.Option("out"))
			return err
		},
	}
}

func TestValidate(t *testing.T) {
	if err := validCommand().Validate(); err != nil {
		t.Fatalf("valid command: %v", err)
	}

	noRun := validCommand()
	noRun.Run = nil
	if err := noRun.Validate(); !errors.Is(err, console.ErrInvalidCommand) {
		t.Fatalf("nil Run err = %v", err)
	}

	cases := []console.Command{
		{Name: "Demo", Run: func(context.Context, *console.Invocation) error { return nil }},
		{Name: "1demo", Run: func(context.Context, *console.Invocation) error { return nil }},
		{Name: "demo", Arguments: []console.Argument{{Name: "Bad"}}, Run: func(context.Context, *console.Invocation) error { return nil }},
		{Name: "demo", Arguments: []console.Argument{{Name: "a"}, {Name: "a"}}, Run: func(context.Context, *console.Invocation) error { return nil }},
		{Name: "demo", Arguments: []console.Argument{{Name: "opt"}, {Name: "req", Required: true}}, Run: func(context.Context, *console.Invocation) error { return nil }},
		{Name: "demo", Options: []console.Option{{Name: "Bad", Kind: console.OptionBool}}, Run: func(context.Context, *console.Invocation) error { return nil }},
		{Name: "demo", Options: []console.Option{{Name: "x", Kind: console.OptionBool}, {Name: "x", Kind: console.OptionBool}}, Run: func(context.Context, *console.Invocation) error { return nil }},
		{Name: "demo", Options: []console.Option{{Name: "help", Kind: console.OptionBool}}, Run: func(context.Context, *console.Invocation) error { return nil }},
		{Name: "demo", Options: []console.Option{{Name: "x", Kind: console.OptionBool, Default: "maybe"}}, Run: func(context.Context, *console.Invocation) error { return nil }},
		{Name: "demo", Options: []console.Option{{Name: "x", Kind: console.OptionKind(99)}}, Run: func(context.Context, *console.Invocation) error { return nil }},
	}
	for i, cmd := range cases {
		if err := cmd.Validate(); !errors.Is(err, console.ErrInvalidCommand) {
			t.Errorf("case %d err = %v, want ErrInvalidCommand", i, err)
		}
	}
}

func TestRunParsing(t *testing.T) {
	ctx := context.Background()

	var buf bytes.Buffer
	err := console.Run(ctx, validCommand(), []string{"--json", "--module=admin", "--out", "file.txt", "target", "extra"}, &buf)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got, want := buf.String(), "target|extra|admin|true|true|file.txt"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}

	buf.Reset()
	if err := console.Run(ctx, validCommand(), []string{"target"}, &buf); err != nil {
		t.Fatalf("Run defaults: %v", err)
	}
	if got, want := buf.String(), "target||all|false|true|"; got != want {
		t.Fatalf("defaults output = %q, want %q", got, want)
	}

	buf.Reset()
	if err := console.Run(ctx, validCommand(), []string{"--json=false", "--force=false", "target"}, &buf); err != nil {
		t.Fatalf("Run bool=false: %v", err)
	}
	if got, want := buf.String(), "target||all|false|false|"; got != want {
		t.Fatalf("bool=false output = %q, want %q", got, want)
	}

	// -- stops option parsing; following tokens are positional.
	dashArg := console.Command{
		Name:      "echo",
		Arguments: []console.Argument{{Name: "value", Required: true}},
		Run: func(ctx context.Context, inv *console.Invocation) error {
			_, err := io.WriteString(inv.Out(), inv.Arg("value"))
			return err
		},
	}
	buf.Reset()
	if err := console.Run(ctx, dashArg, []string{"--", "--json"}, &buf); err != nil {
		t.Fatalf("Run --: %v", err)
	}
	if buf.String() != "--json" {
		t.Fatalf("echo = %q", buf.String())
	}

	// Nil context is treated as Background.
	nilCtxCmd := console.Command{
		Name: "ctx",
		Run: func(ctx context.Context, inv *console.Invocation) error {
			if ctx == nil {
				return errors.New("nil ctx")
			}
			return nil
		},
	}
	if err := console.Run(nil, nilCtxCmd, nil, nil); err != nil { //nolint:staticcheck // nil ctx is supported
		t.Fatalf("Run(nil ctx): %v", err)
	}

	// Bare "-" is accepted as a positional value.
	buf.Reset()
	if err := console.Run(ctx, dashArg, []string{"-"}, &buf); err != nil {
		t.Fatalf("Run(-): %v", err)
	}
	if buf.String() != "-" {
		t.Fatalf("dash output = %q", buf.String())
	}
}

func TestRunErrors(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"unknown long", []string{"--nope", "target"}, "unknown option --nope"},
		{"unknown short", []string{"-x", "target"}, "unknown option \"-x\""},
		{"missing option value", []string{"--module"}, "requires a value"},
		{"invalid bool", []string{"--json=maybe", "target"}, "boolean value"},
		{"missing required arg", nil, "missing required argument <target>"},
		{"too many args", []string{"a", "b", "c"}, "too many arguments"},
		{"empty dashed option", []string{"--=x", "target"}, "invalid option"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := console.Run(ctx, validCommand(), tc.args, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want contains %q", err, tc.want)
			}
		})
	}
}

func TestRunHelp(t *testing.T) {
	for _, flag := range []string{"--help", "-h"} {
		called := false
		cmd := validCommand()
		cmd.Run = func(context.Context, *console.Invocation) error {
			called = true
			return nil
		}
		var buf bytes.Buffer
		if err := console.Run(context.Background(), cmd, []string{flag}, &buf); err != nil {
			t.Fatalf("%s: %v", flag, err)
		}
		if called {
			t.Fatalf("%s executed Run", flag)
		}
		if !strings.Contains(buf.String(), "Usage: demo:run") || !strings.Contains(buf.String(), "--module <value>") {
			t.Fatalf("%s usage = %q", flag, buf.String())
		}
	}
}

func TestUsage(t *testing.T) {
	usage := validCommand().Usage()
	for _, want := range []string{
		"Usage: demo:run [options] <target> [extra]",
		"run a demo",
		"target",
		"--json",
		"--module <value>",
		"(default: all)",
		"-h, --help",
	} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage missing %q:\n%s", want, usage)
		}
	}
}
