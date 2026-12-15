package event_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/baibanser/modra/event"
)

type userCreated struct {
	ID int64
}

func (userCreated) EventName() string { return "user.created" }

type orderPaid struct{ ID int64 }

func TestDispatchOrderAndErrors(t *testing.T) {
	bus := event.NewBus()
	var calls []string
	if err := bus.Listen(
		event.On("audit", func(ctx context.Context, ev userCreated) error {
			calls = append(calls, "audit")
			return nil
		}),
		event.On("notify", func(ctx context.Context, ev userCreated) error {
			calls = append(calls, "notify")
			return errors.New("notify failed")
		}),
		event.On("last", func(ctx context.Context, ev userCreated) error {
			calls = append(calls, "last")
			return nil
		}),
	); err != nil {
		t.Fatalf("Listen: %v", err)
	}
	err := event.Dispatch(context.Background(), bus, userCreated{ID: 1})
	if err == nil || !strings.Contains(err.Error(), "notify failed") {
		t.Fatalf("Dispatch err = %v", err)
	}
	if len(calls) != 3 || calls[0] != "audit" || calls[1] != "notify" || calls[2] != "last" {
		t.Fatalf("calls = %#v", calls)
	}
	if got := event.EventName(userCreated{}); got != "user.created" {
		t.Fatalf("EventName = %q", got)
	}
}

func TestListenValidationAndDuplicate(t *testing.T) {
	bus := event.NewBus()
	if err := bus.Listen(event.On("Bad Name", func(context.Context, userCreated) error { return nil })); err == nil {
		t.Fatal("invalid listener name accepted")
	}
	if err := bus.Listen(event.Listener{}); err == nil {
		t.Fatal("empty listener accepted")
	}
	ok := event.On("first", func(context.Context, userCreated) error { return nil })
	if err := bus.Listen(ok); err != nil {
		t.Fatalf("first Listen: %v", err)
	}
	if err := bus.Listen(ok); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate err = %v", err)
	}
	// Atomic rejection: valid listener in the same batch must not be added.
	if err := bus.Listen(
		event.On("second", func(context.Context, userCreated) error { return nil }),
		event.On("first", func(context.Context, userCreated) error { return nil }),
	); err == nil {
		t.Fatal("duplicate batch accepted")
	}
	names := bus.Names()
	if len(names) != 1 || names[0] != "first" {
		t.Fatalf("names after failed batch = %#v", names)
	}
}

func TestDispatchIsolationAndNilBus(t *testing.T) {
	bus := event.NewBus()
	hit := false
	if err := bus.Listen(event.On("order", func(context.Context, orderPaid) error {
		hit = true
		return nil
	})); err != nil {
		t.Fatal(err)
	}
	if err := event.Dispatch(context.Background(), bus, userCreated{ID: 1}); err != nil {
		t.Fatal(err)
	}
	if hit {
		t.Fatal("listener for another event type was called")
	}
	if err := event.Dispatch[userCreated](context.Background(), nil, userCreated{}); err != nil {
		t.Fatalf("nil bus: %v", err)
	}
}

func TestConcurrentDispatch(t *testing.T) {
	bus := event.NewBus()
	var mu sync.Mutex
	count := 0
	if err := bus.Listen(event.On("count", func(context.Context, orderPaid) error {
		mu.Lock()
		count++
		mu.Unlock()
		return nil
	})); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := event.Dispatch(context.Background(), bus, orderPaid{ID: 1}); err != nil {
				t.Errorf("Dispatch: %v", err)
			}
		}()
	}
	wg.Wait()
	if count != 16 {
		t.Fatalf("count = %d", count)
	}
}

func TestNamesKeepRegistrationOrder(t *testing.T) {
	bus := event.NewBus()
	noopUser := func(context.Context, userCreated) error { return nil }
	noopOrder := func(context.Context, orderPaid) error { return nil }
	if err := bus.Listen(
		event.On("user-a", noopUser),
		event.On("order-a", noopOrder),
		event.On("user-b", noopUser),
	); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		names := bus.Names()
		want := []string{"user-a", "order-a", "user-b"}
		if len(names) != len(want) {
			t.Fatalf("names = %#v", names)
		}
		for j := range want {
			if names[j] != want[j] {
				t.Fatalf("names = %#v, want %#v", names, want)
			}
		}
	}
}

func TestDispatchRecoversPanicAndHonorsCanceledContext(t *testing.T) {
	bus := event.NewBus()
	afterCalled := false
	if err := bus.Listen(
		event.On("boom", func(context.Context, userCreated) error {
			panic("listener exploded")
		}),
		event.On("after", func(context.Context, userCreated) error {
			afterCalled = true
			return nil
		}),
	); err != nil {
		t.Fatal(err)
	}
	err := event.Dispatch(context.Background(), bus, userCreated{ID: 1})
	if err == nil || !strings.Contains(err.Error(), "panic") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("panic Dispatch err = %v", err)
	}
	if !afterCalled {
		t.Fatal("listener after panic was not called")
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	afterCalled = false
	err = event.Dispatch(canceled, bus, userCreated{ID: 2})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Dispatch err = %v, want context.Canceled", err)
	}
	if afterCalled {
		t.Fatal("listener ran with canceled context")
	}
}
