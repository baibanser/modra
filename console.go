package modra

import (
	"context"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/modra-framework/modra/console"
)

// RunConsole configures the App when needed and runs a built-in or module
// command. It does not call os.Exit; errors are returned to the caller.
func (a *App) RunConsole(ctx context.Context, args []string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	switch a.State() {
	case StateNew:
		if err := a.Configure(ctx); err != nil {
			return err
		}
	case StateFailed:
		return fmt.Errorf("%w: app failed", ErrInvalidState)
	}

	commands := a.consoleCommands()
	out := a.consoleWriter()
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		if len(args) > 1 && args[0] == "help" {
			cmd, ok := findCommand(commands, args[1])
			if !ok {
				return fmt.Errorf("modra: unknown command %q", args[1])
			}
			_, err := io.WriteString(out, cmd.Usage())
			return err
		}
		return writeCommandList(commands, out)
	}

	cmd, ok := findCommand(commands, args[0])
	if !ok {
		return fmt.Errorf("modra: unknown command %q", args[0])
	}
	if cmd.RequiresBoot && a.State() == StateConfigured && !hasHelpFlag(args[1:]) {
		if err := a.Boot(ctx); err != nil {
			return err
		}
	}
	return console.Run(ctx, cmd, args[1:], out)
}

func (a *App) consoleWriter() io.Writer {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.consoleOut == nil {
		return os.Stdout
	}
	return a.consoleOut
}

func (a *App) consoleCommands() []console.Command {
	commands := append([]console.Command{}, a.builtinCommands()...)
	for _, m := range a.Modules() {
		commands = append(commands, m.Commands()...)
	}
	sort.Slice(commands, func(i, j int) bool { return commands[i].Name < commands[j].Name })
	return commands
}

func (a *App) validateCommandNames() error {
	names := make(map[string]string)
	for _, cmd := range a.builtinCommands() {
		if cmd.Name == "" {
			continue
		}
		names[cmd.Name] = "built-in"
	}
	for _, m := range a.modules {
		for _, cmd := range m.Commands() {
			if where, ok := names[cmd.Name]; ok {
				return fmt.Errorf("modra: duplicate command %q (%s and module %q)", cmd.Name, where, m.Name())
			}
			names[cmd.Name] = "module " + m.Name()
		}
	}
	return nil
}

func findCommand(commands []console.Command, name string) (console.Command, bool) {
	for _, cmd := range commands {
		if cmd.Name == name {
			return cmd, true
		}
	}
	return console.Command{}, false
}

func hasHelpFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if arg == "--help" || arg == "-h" {
			return true
		}
	}
	return false
}

func writeCommandList(commands []console.Command, out io.Writer) error {
	var b strings.Builder
	b.WriteString("Commands:\n")
	for _, cmd := range commands {
		fmt.Fprintf(&b, "  %-18s %s\n", cmd.Name, firstLine(cmd.Description))
	}
	_, err := io.WriteString(out, b.String())
	return err
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
