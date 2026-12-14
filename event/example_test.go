package event_test

import (
	"context"
	"fmt"

	"github.com/modra-framework/modra/event"
)

type ExampleEvent struct {
	Name string
}

func (e ExampleEvent) EventName() string { return "example.event" }

func ExampleOn() {
	bus := event.NewBus()
	_ = bus.Listen(event.On("printer", func(ctx context.Context, ev ExampleEvent) error {
		fmt.Println("handled", ev.Name)
		return nil
	}))
	_ = event.Dispatch(context.Background(), bus, ExampleEvent{Name: "demo"})
	// Output: handled demo
}
