// Package event provides typed, synchronous in-process events.
package event

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"sync"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/baibanser/modra/observability"
)

var listenerNamePattern = regexp.MustCompile(`^[a-z][a-z0-9:_-]*$`)

// Option configures a Bus.
type Option func(*Bus)

// WithTelemetry attaches telemetry used for dispatch spans.
func WithTelemetry(telemetry *observability.Telemetry) Option {
	return func(b *Bus) {
		if telemetry != nil {
			b.telemetry = telemetry
		}
	}
}

// Listener is a typed event listener created with On.
type Listener struct {
	name string
	typ  reflect.Type
	fn   reflect.Value
}

// On creates a typed listener. Listener names must be unique within a Bus.
func On[T any](name string, fn func(context.Context, T) error) Listener {
	return Listener{
		name: name,
		typ:  reflect.TypeOf((*T)(nil)).Elem(),
		fn:   reflect.ValueOf(fn),
	}
}

// Name returns the listener name.
func (l Listener) Name() string { return l.name }

// EventType returns the event type handled by the listener.
func (l Listener) EventType() reflect.Type { return l.typ }

// Validate checks the listener name and handler.
func (l Listener) Validate() error {
	if !listenerNamePattern.MatchString(l.name) {
		return fmt.Errorf("event: invalid listener name %q", l.name)
	}
	if !l.fn.IsValid() || l.fn.Kind() != reflect.Func || l.fn.IsNil() {
		return fmt.Errorf("event: listener %q has no handler", l.name)
	}
	return nil
}

// Bus is a synchronous typed-in process event bus.
type Bus struct {
	mu        sync.RWMutex
	telemetry *observability.Telemetry
	byType    map[reflect.Type][]Listener
	names     map[string]bool
	order     []string
}

// NewBus creates an empty event bus.
func NewBus(opts ...Option) *Bus {
	b := &Bus{
		byType: make(map[reflect.Type][]Listener),
		names:  make(map[string]bool),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(b)
		}
	}
	return b
}

// Listen registers listeners atomically. It rejects invalid or duplicate names.
func (b *Bus) Listen(listeners ...Listener) error {
	if b == nil {
		return errors.New("event: nil bus")
	}
	if len(listeners) == 0 {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	seen := make(map[string]bool, len(listeners))
	for _, l := range listeners {
		if err := l.Validate(); err != nil {
			return err
		}
		if b.names[l.name] || seen[l.name] {
			return fmt.Errorf("event: duplicate listener %q", l.name)
		}
		seen[l.name] = true
	}
	for _, l := range listeners {
		b.byType[l.typ] = append(b.byType[l.typ], l)
		b.names[l.name] = true
		b.order = append(b.order, l.name)
	}
	return nil
}

// Names returns registered listener names in registration order.
func (b *Bus) Names() []string {
	if b == nil {
		return nil
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	names := make([]string, len(b.order))
	copy(names, b.order)
	return names
}

// Dispatch invokes all listeners registered for T synchronously in registration
// order. Errors from listeners are joined and returned after all listeners run.
func Dispatch[T any](ctx context.Context, b *Bus, ev T) error {
	if b == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	typ := reflect.TypeOf((*T)(nil)).Elem()
	b.mu.RLock()
	listeners := append([]Listener(nil), b.byType[typ]...)
	telemetry := b.telemetry
	b.mu.RUnlock()

	name := EventName(ev)
	ctx, span := telemetry.Tracer("modra/event").Start(ctx, "event "+name,
		trace.WithAttributes(attribute.String("event.name", name)))
	defer span.End()

	if len(listeners) == 0 {
		return nil
	}
	value := reflect.ValueOf(ev)
	if !value.IsValid() {
		value = reflect.Zero(typ)
	}
	var errs []error
	for _, listener := range listeners {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			break
		}
		if err := callListener(ctx, listener, value); err != nil {
			errs = append(errs, fmt.Errorf("listener %q: %w", listener.name, err))
		}
	}
	err := errors.Join(errs...)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	return err
}

func callListener(ctx context.Context, listener Listener, value reflect.Value) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic: %v", recovered)
		}
	}()
	out := listener.fn.Call([]reflect.Value{reflect.ValueOf(ctx), value})
	if len(out) == 0 || !out[0].IsValid() || out[0].IsNil() {
		return nil
	}
	if callErr, ok := out[0].Interface().(error); ok && callErr != nil {
		return callErr
	}
	return nil
}

// EventName returns the observability name of an event.
func EventName(ev any) string {
	if ev == nil {
		return "nil"
	}
	if named, ok := ev.(interface{ EventName() string }); ok {
		if name := strings.TrimSpace(named.EventName()); name != "" {
			return name
		}
	}
	return reflect.TypeOf(ev).String()
}
