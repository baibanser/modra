package scheduler_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baibanser/modra/scheduler"
)

func TestNextCron(t *testing.T) {
	from := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		spec string
		from time.Time
		want time.Time
	}{
		{"* * * * *", from, time.Date(2026, 1, 1, 10, 1, 0, 0, time.UTC)},
		{"*/15 * * * *", from, time.Date(2026, 1, 1, 10, 15, 0, 0, time.UTC)},
		{"5-7,10 10 * * *", from, time.Date(2026, 1, 1, 10, 5, 0, 0, time.UTC)},
		{"0 12 * * *", from, time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)},
		{"0 0 * * 1", time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 12, 0, 0, 0, 0, time.UTC)},
		{"0 0 1 * *", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)},
		{"0 0 29 2 *", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		got, err := scheduler.Next(tc.spec, tc.from)
		if err != nil {
			t.Errorf("Next(%q): %v", tc.spec, err)
			continue
		}
		if !got.Equal(tc.want) {
			t.Errorf("Next(%q) = %s, want %s", tc.spec, got.Format(time.RFC3339), tc.want.Format(time.RFC3339))
		}
	}
	for _, spec := range []string{"", "* * * *", "60 * * * *", "*/0 * * * *", "* * * * 9", "bad * * * *"} {
		if _, err := scheduler.Next(spec, from); err == nil {
			t.Errorf("Next(%q) succeeded", spec)
		}
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestSchedulerValidation(t *testing.T) {
	s := scheduler.New(scheduler.WithLogger(discardLogger()))
	handler := func(context.Context) error { return nil }
	if err := s.Add("", "* * * * *", handler); err == nil {
		t.Fatal("empty name accepted")
	}
	if err := s.Add("bad", "bad", handler); err == nil {
		t.Fatal("invalid cron accepted")
	}
	if err := s.Add("nil", "* * * * *", nil); err == nil {
		t.Fatal("nil handler accepted")
	}
	if err := s.Every("bad-interval", 0, handler); err == nil {
		t.Fatal("zero interval accepted")
	}
	if err := s.Add("task", "*/5 * * * *", handler); err != nil {
		t.Fatal(err)
	}
	if err := s.Add("task", "*/5 * * * *", handler); err == nil {
		t.Fatal("duplicate task accepted")
	}
	if err := s.Every("task", time.Second, handler); err == nil {
		t.Fatal("duplicate interval task accepted")
	}
}

func TestSchedulerRunEveryAndCancel(t *testing.T) {
	s := scheduler.New(scheduler.WithLogger(discardLogger()))
	ticks := make(chan struct{}, 10)
	if err := s.Every("tick", 10*time.Millisecond, func(ctx context.Context) error {
		select {
		case ticks <- struct{}{}:
		default:
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	select {
	case <-ticks:
	case <-time.After(2 * time.Second):
		t.Fatal("task did not run")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop")
	}
}

func TestSchedulerSingleFlightAndErrorContinues(t *testing.T) {
	s := scheduler.New(scheduler.WithLogger(discardLogger()))
	release := make(chan struct{})
	started := make(chan struct{}, 10)
	var concurrent, maxConcurrent atomic.Int32
	if err := s.Every("slow", 5*time.Millisecond, func(ctx context.Context) error {
		c := concurrent.Add(1)
		for {
			m := maxConcurrent.Load()
			if c <= m || maxConcurrent.CompareAndSwap(m, c) {
				break
			}
		}
		started <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
		}
		concurrent.Add(-1)
		return errors.New("task error")
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first run did not start")
	}
	close(release)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduler stopped after task error")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop")
	}
	if maxConcurrent.Load() > 1 {
		t.Fatalf("max concurrent = %d", maxConcurrent.Load())
	}
}

func TestSchedulerCancelWaitsForInFlight(t *testing.T) {
	s := scheduler.New(scheduler.WithLogger(discardLogger()))
	started := make(chan struct{})
	finished := make(chan struct{})
	if err := s.Every("wait", 5*time.Millisecond, func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		close(finished)
		return ctx.Err()
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("task did not start")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not wait for in-flight task")
	}
	select {
	case <-finished:
	default:
		t.Fatal("Run returned before in-flight task finished")
	}
}

func TestSchedulerTaskTimeout(t *testing.T) {
	s := scheduler.New(scheduler.WithLogger(discardLogger()), scheduler.WithTaskTimeout(15*time.Millisecond))
	errCh := make(chan error, 1)
	if err := s.Every("timeout", 5*time.Millisecond, func(ctx context.Context) error {
		<-ctx.Done()
		select {
		case errCh <- ctx.Err():
		default:
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	select {
	case err := <-errCh:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("task ctx err = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("task timeout did not fire")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop")
	}
}

func TestSchedulerAddAfterRunAndNoTasks(t *testing.T) {
	s := scheduler.New(scheduler.WithLogger(discardLogger()))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	time.Sleep(20 * time.Millisecond)

	ran := make(chan struct{}, 1)
	if err := s.Every("late", time.Second, func(context.Context) error {
		// First run is one interval after registration; speed up using Add instead.
		select {
		case ran <- struct{}{}:
		default:
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_ = ran
	tick := make(chan struct{}, 1)
	if err := s.Add("late-cron", "* * * * *", func(context.Context) error {
		select {
		case tick <- struct{}{}:
		default:
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_ = tick
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop")
	}
}

func TestSchedulerAddAfterRunActuallyExecutes(t *testing.T) {
	s := scheduler.New(scheduler.WithLogger(discardLogger()))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	time.Sleep(20 * time.Millisecond)

	ran := make(chan struct{}, 1)
	if err := s.Every("late", 10*time.Millisecond, func(context.Context) error {
		select {
		case ran <- struct{}{}:
		default:
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ran:
	case <-time.After(2 * time.Second):
		t.Fatal("task added after Run did not execute")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop")
	}
}

func TestSchedulerPanicRecovery(t *testing.T) {
	s := scheduler.New(scheduler.WithLogger(discardLogger()))
	var count atomic.Int32
	ran := make(chan struct{}, 1)
	if err := s.Every("panic", 10*time.Millisecond, func(context.Context) error {
		if count.Add(1) == 1 {
			panic("boom")
		}
		select {
		case ran <- struct{}{}:
		default:
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	select {
	case <-ran:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduler did not continue after panic")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop")
	}
}

func TestSchedulerShutdownBoundedForStuckHandler(t *testing.T) {
	s := scheduler.New(scheduler.WithLogger(discardLogger()), scheduler.WithTaskTimeout(20*time.Millisecond))
	started := make(chan struct{})
	block := make(chan struct{})
	if err := s.Every("stuck", 5*time.Millisecond, func(context.Context) error {
		close(started)
		<-block
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("task did not start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		close(block)
		t.Fatal("Run blocked on stuck handler")
	}
	close(block)
}
