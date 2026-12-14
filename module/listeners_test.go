package module

import (
	"context"
	"strings"
	"testing"

	"github.com/modra-framework/modra/event"
)

type listenerTestEvent struct{}

func TestListeners(t *testing.T) {
	first := event.On("admin:first", func(context.Context, listenerTestEvent) error { return nil })
	second := event.On("admin:second", func(context.Context, listenerTestEvent) error { return nil })
	m := New("admin", Listeners(first, second))
	if err := m.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	listeners := m.Listeners()
	if len(listeners) != 2 || listeners[0].Name() != "admin:first" || listeners[1].Name() != "admin:second" {
		t.Fatalf("listeners = %#v", listeners)
	}
	listeners[0] = event.Listener{}
	if got := m.Listeners()[0].Name(); got != "admin:first" {
		t.Fatalf("Listeners did not return a copy: %q", got)
	}
}

func TestListenersValidation(t *testing.T) {
	badName := New("admin", Listeners(event.On("Bad Name", func(context.Context, listenerTestEvent) error { return nil })))
	if err := badName.Validate(); err == nil || !strings.Contains(err.Error(), "listener") {
		t.Fatalf("bad name err = %v", err)
	}
	dup := New("admin",
		Listeners(event.On("admin:same", func(context.Context, listenerTestEvent) error { return nil })),
		Listeners(event.On("admin:same", func(context.Context, listenerTestEvent) error { return nil })),
	)
	if err := dup.Validate(); err == nil || !strings.Contains(err.Error(), "duplicate listener") {
		t.Fatalf("duplicate err = %v", err)
	}
	empty := New("admin", Listeners(event.Listener{}))
	if err := empty.Validate(); err == nil {
		t.Fatal("empty listener accepted")
	}
}
