// Package scheduler provides single-process cron and interval scheduling.
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/baibanser/modra/observability"
)

// Option configures a Scheduler.
type Option func(*Scheduler)

// WithLocation sets the time zone used for cron evaluation.
func WithLocation(loc *time.Location) Option {
	return func(s *Scheduler) {
		if loc != nil {
			s.location = loc
		}
	}
}

// WithTelemetry attaches telemetry used for task spans and metrics.
func WithTelemetry(telemetry *observability.Telemetry) Option {
	return func(s *Scheduler) {
		if telemetry != nil {
			s.telemetry = telemetry
		}
	}
}

// WithTaskTimeout sets the default per-task execution timeout.
func WithTaskTimeout(timeout time.Duration) Option {
	return func(s *Scheduler) {
		if timeout > 0 {
			s.taskTimeout = timeout
		}
	}
}

// WithLogger sets the logger used for task errors.
func WithLogger(logger *slog.Logger) Option {
	return func(s *Scheduler) {
		if logger != nil {
			s.logger = logger
		}
	}
}

type task struct {
	name     string
	spec     string
	interval time.Duration
	handler  func(context.Context) error
	next     time.Time
	running  atomic.Bool
}

// Scheduler runs cron and interval tasks in one process.
type Scheduler struct {
	mu          sync.Mutex
	tasks       map[string]*task
	location    *time.Location
	telemetry   *observability.Telemetry
	taskTimeout time.Duration
	logger      *slog.Logger
	wake        chan struct{}
	running     bool

	runs     metric.Int64Counter
	duration metric.Float64Histogram
}

// New creates an empty Scheduler.
func New(opts ...Option) *Scheduler {
	s := &Scheduler{
		tasks:       make(map[string]*task),
		location:    time.Local,
		taskTimeout: 30 * time.Second,
		logger:      slog.Default(),
		wake:        make(chan struct{}, 1),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	meter := s.telemetry.Meter("modra/scheduler")
	s.runs, _ = meter.Int64Counter("scheduler.task.runs")
	s.duration, _ = meter.Float64Histogram("scheduler.task.duration", metric.WithUnit("s"))
	return s
}

// Add registers a cron task with a unique name.
func (s *Scheduler) Add(name, spec string, handler func(context.Context) error) error {
	if s == nil {
		return errors.New("scheduler: nil scheduler")
	}
	if name == "" {
		return errors.New("scheduler: empty task name")
	}
	if handler == nil {
		return fmt.Errorf("scheduler: task %q has no handler", name)
	}
	if _, err := parseCron(spec); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.tasks[name]; exists {
		return fmt.Errorf("scheduler: duplicate task %q", name)
	}
	t := &task{name: name, spec: spec, handler: handler}
	if s.running {
		if err := s.scheduleLocked(t, time.Now()); err != nil {
			return err
		}
	}
	s.tasks[name] = t
	if s.running {
		s.signalWakeLocked()
	}
	return nil
}

// Every registers an interval task with a unique name.
func (s *Scheduler) Every(name string, interval time.Duration, handler func(context.Context) error) error {
	if s == nil {
		return errors.New("scheduler: nil scheduler")
	}
	if name == "" {
		return errors.New("scheduler: empty task name")
	}
	if handler == nil {
		return fmt.Errorf("scheduler: task %q has no handler", name)
	}
	if interval <= 0 {
		return fmt.Errorf("scheduler: task %q interval must be positive", name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.tasks[name]; exists {
		return fmt.Errorf("scheduler: duplicate task %q", name)
	}
	t := &task{name: name, interval: interval, handler: handler}
	if s.running {
		if err := s.scheduleLocked(t, time.Now()); err != nil {
			return err
		}
	}
	s.tasks[name] = t
	if s.running {
		s.signalWakeLocked()
	}
	return nil
}

func (s *Scheduler) scheduleLocked(t *task, now time.Time) error {
	next, err := nextTaskTime(t, now.In(s.location))
	if err != nil {
		return err
	}
	t.next = next
	return nil
}

func (s *Scheduler) signalWakeLocked() {
	if s.wake == nil {
		return
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Run executes scheduled tasks until ctx is canceled. It waits for in-flight
// tasks to return before returning and returns nil after a graceful cancel.
func (s *Scheduler) Run(ctx context.Context) error {
	if s == nil {
		return errors.New("scheduler: nil scheduler")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.Lock()
	s.running = true
	if s.wake == nil {
		s.wake = make(chan struct{}, 1)
	}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()
	if err := s.initializeNext(time.Now()); err != nil {
		return err
	}
	var wg sync.WaitGroup
	for {
		next, ok := s.earliestNext()
		if !ok {
			select {
			case <-ctx.Done():
				s.waitInflight(&wg)
				return nil
			case <-s.wake:
				continue
			}
		}
		delay := time.Until(next)
		if delay < 0 {
			delay = 0
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			s.waitInflight(&wg)
			return nil
		case <-s.wake:
			timer.Stop()
			continue
		case now := <-timer.C:
			due := s.takeDue(now.In(s.location))
			for _, t := range due {
				if !t.running.CompareAndSwap(false, true) {
					continue
				}
				wg.Add(1)
				go func(t *task) {
					defer wg.Done()
					defer t.running.Store(false)
					s.execute(ctx, t)
				}(t)
			}
		}
	}
}

func (s *Scheduler) waitInflight(wg *sync.WaitGroup) {
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	timeout := s.taskTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
		if s.logger != nil {
			s.logger.Error("scheduler shutdown timed out waiting for in-flight tasks")
		}
	}
}

func (s *Scheduler) initializeNext(now time.Time) error {
	now = now.In(s.location)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.tasks {
		if !t.next.IsZero() {
			continue
		}
		next, err := nextTaskTime(t, now)
		if err != nil {
			return err
		}
		t.next = next
	}
	return nil
}

func nextTaskTime(t *task, from time.Time) (time.Time, error) {
	if t.interval > 0 {
		return from.Add(t.interval), nil
	}
	return Next(t.spec, from.In(from.Location()))
}

func (s *Scheduler) earliestNext() (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var earliest time.Time
	found := false
	for _, t := range s.tasks {
		if t.next.IsZero() {
			continue
		}
		if !found || t.next.Before(earliest) {
			earliest = t.next
			found = true
		}
	}
	return earliest, found
}

func (s *Scheduler) takeDue(now time.Time) []*task {
	s.mu.Lock()
	defer s.mu.Unlock()
	var due []*task
	names := make([]string, 0, len(s.tasks))
	for name := range s.tasks {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		t := s.tasks[name]
		if t.next.IsZero() || t.next.After(now) {
			continue
		}
		due = append(due, t)
		if t.interval > 0 {
			diff := now.Sub(t.next)
			if diff < 0 {
				diff = 0
			}
			steps := diff/t.interval + 1
			t.next = t.next.Add(steps * t.interval)
			continue
		}
		next, err := nextTaskTime(t, now)
		if err != nil {
			t.next = now.Add(time.Hour)
		} else {
			t.next = next
		}
	}
	return due
}

func (s *Scheduler) execute(ctx context.Context, t *task) {
	start := time.Now()
	tctx, span := s.telemetry.Tracer("modra/scheduler").Start(ctx, "scheduler.task",
		trace.WithAttributes(attribute.String("scheduler.task.name", t.name)))
	defer span.End()

	timeout := s.taskTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	runCtx, cancel := context.WithTimeout(tctx, timeout)
	err := runTask(runCtx, t.handler)
	cancel()
	status := "success"
	if err != nil {
		status = "error"
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		if s.logger != nil {
			s.logger.Error("scheduler task failed", "task", t.name, "error", err)
		}
	}
	if s.runs != nil {
		s.runs.Add(tctx, 1, metric.WithAttributes(
			attribute.String("scheduler.task.name", t.name),
			attribute.String("status", status),
		))
	}
	if s.duration != nil {
		s.duration.Record(tctx, time.Since(start).Seconds(), metric.WithAttributes(
			attribute.String("scheduler.task.name", t.name),
			attribute.String("status", status),
		))
	}
}

func runTask(ctx context.Context, handler func(context.Context) error) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("scheduler: task panic: %v", recovered)
		}
	}()
	return handler(ctx)
}
