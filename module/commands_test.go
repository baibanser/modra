package module

import (
	"context"
	"strings"
	"testing"

	"github.com/modra-framework/modra/console"
)

func testCommand(name string) console.Command {
	return console.Command{
		Name:        name,
		Description: "test command",
		Run: func(context.Context, *console.Invocation) error {
			return nil
		},
	}
}

func TestCommands(t *testing.T) {
	m := New("admin", Commands(testCommand("admin:sync"), testCommand("admin:list")))
	if err := m.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	cmds := m.Commands()
	if len(cmds) != 2 || cmds[0].Name != "admin:sync" || cmds[1].Name != "admin:list" {
		t.Fatalf("commands = %#v", cmds)
	}
	cmds[0].Name = "mutated"
	if got := m.Commands()[0].Name; got != "admin:sync" {
		t.Fatalf("Commands did not return a copy: %q", got)
	}
}

func TestCommandsValidation(t *testing.T) {
	invalid := New("admin", Commands(console.Command{Name: "admin:bad"}))
	if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "command") {
		t.Fatalf("invalid command err = %v", err)
	}

	duplicate := New("admin", Commands(testCommand("admin:sync"), testCommand("admin:sync")))
	if err := duplicate.Validate(); err == nil || !strings.Contains(err.Error(), "duplicate command") {
		t.Fatalf("duplicate command err = %v", err)
	}

	invalidName := New("admin", Commands(testCommand("Bad Name")))
	if err := invalidName.Validate(); err == nil {
		t.Fatal("invalid command name accepted")
	}
}
