package lifecycle

import (
	"errors"
	"sync"
	"testing"
)

func TestStateString(t *testing.T) {
	cases := map[State]string{
		StateNew:        "new",
		StateConfigured: "configured",
		StateReady:      "ready",
		StateRunning:    "running",
		StateStopping:   "stopping",
		StateStopped:    "stopped",
		StateFailed:     "failed",
	}
	for state, want := range cases {
		if got := state.String(); got != want {
			t.Errorf("State(%d).String() = %q, want %q", state, got, want)
		}
	}
}

func TestConfigureOnce(t *testing.T) {
	m := New()
	if err := m.Configure(); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if got := m.State(); got != StateConfigured {
		t.Fatalf("state = %s, want configured", got)
	}
	if err := m.Configure(); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("second Configure error = %v, want ErrInvalidState", err)
	}
}

func TestBootBeforeConfigure(t *testing.T) {
	m := New()
	_, _, err := m.BeginBoot()
	if !errors.Is(err, ErrInvalidState) {
		t.Fatalf("BeginBoot error = %v, want ErrInvalidState", err)
	}
}

func TestBootOnce(t *testing.T) {
	m := New()
	if err := m.Configure(); err != nil {
		t.Fatal(err)
	}
	_, owner, err := m.BeginBoot()
	if err != nil {
		t.Fatal(err)
	}
	if !owner {
		t.Fatal("first BeginBoot should be owner")
	}
	m.FinishBoot(nil)
	if got := m.State(); got != StateReady {
		t.Fatalf("state = %s, want ready", got)
	}
	if _, _, err := m.BeginBoot(); !errors.Is(err, ErrAlreadyBooted) {
		t.Fatalf("second BeginBoot error = %v, want ErrAlreadyBooted", err)
	}
}

func TestConcurrentBoot(t *testing.T) {
	m := New()
	if err := m.Configure(); err != nil {
		t.Fatal(err)
	}

	const waiters = 8
	entered := make(chan struct{}, waiters)
	results := make(chan error, waiters)

	_, owner, err := m.BeginBoot()
	if err != nil {
		t.Fatal(err)
	}
	if !owner {
		t.Fatal("expected owner")
	}

	var wg sync.WaitGroup
	wg.Add(waiters)
	for i := 0; i < waiters; i++ {
		go func() {
			defer wg.Done()
			wait, owner, err := m.BeginBoot()
			if err != nil {
				results <- err
				return
			}
			if owner {
				results <- errors.New("unexpected second owner")
				return
			}
			entered <- struct{}{}
			results <- <-wait
		}()
	}

	for i := 0; i < waiters; i++ {
		<-entered
	}
	m.FinishBoot(nil)
	wg.Wait()
	close(results)

	for err := range results {
		if err != nil {
			t.Fatalf("waiter result: %v", err)
		}
	}
	if got := m.State(); got != StateReady {
		t.Fatalf("state = %s, want ready", got)
	}
}

func TestBootFailure(t *testing.T) {
	m := New()
	if err := m.Configure(); err != nil {
		t.Fatal(err)
	}
	wait, owner, err := m.BeginBoot()
	if err != nil {
		t.Fatal(err)
	}
	if !owner {
		t.Fatal("expected owner")
	}
	bootErr := errors.New("boom")
	m.FinishBoot(bootErr)
	if got := m.State(); got != StateFailed {
		t.Fatalf("state = %s, want failed", got)
	}
	if got := <-wait; !errors.Is(got, bootErr) {
		t.Fatalf("wait result = %v, want boom", got)
	}
	if _, _, err := m.BeginBoot(); !errors.Is(err, bootErr) {
		t.Fatalf("BeginBoot after failure = %v, want boom", err)
	}

	shutdownWait, owner, err := m.BeginShutdown()
	if err != nil {
		t.Fatal(err)
	}
	if !owner {
		t.Fatal("expected shutdown owner")
	}
	m.FinishShutdown(nil)
	if got := <-shutdownWait; got != nil {
		t.Fatalf("shutdown result = %v", got)
	}
	if got := m.State(); got != StateFailed {
		t.Fatalf("state after shutdown = %s, want failed", got)
	}
	if wait, owner, err := m.BeginShutdown(); err != nil || owner || wait != nil {
		t.Fatalf("second shutdown = (%v, %v, %v), want no-op", wait, owner, err)
	}
}

func TestShutdownIdempotent(t *testing.T) {
	m := New()
	if err := m.Configure(); err != nil {
		t.Fatal(err)
	}
	if _, owner, err := m.BeginBoot(); err != nil || !owner {
		t.Fatalf("BeginBoot = %v, owner=%v", err, owner)
	}
	m.FinishBoot(nil)

	wait, owner, err := m.BeginShutdown()
	if err != nil {
		t.Fatal(err)
	}
	if !owner {
		t.Fatal("expected shutdown owner")
	}
	if got := m.State(); got != StateStopping {
		t.Fatalf("state during shutdown = %s, want stopping", got)
	}
	m.FinishShutdown(nil)
	if got := <-wait; got != nil {
		t.Fatalf("shutdown result = %v", got)
	}
	if got := m.State(); got != StateStopped {
		t.Fatalf("state = %s, want stopped", got)
	}
	if wait, owner, err := m.BeginShutdown(); err != nil || owner || wait != nil {
		t.Fatalf("second shutdown = (%v, %v, %v), want no-op", wait, owner, err)
	}
}

func TestShutdownFromNew(t *testing.T) {
	m := New()
	wait, owner, err := m.BeginShutdown()
	if err != nil {
		t.Fatal(err)
	}
	if !owner {
		t.Fatal("expected shutdown owner")
	}
	m.FinishShutdown(nil)
	if got := <-wait; got != nil {
		t.Fatalf("shutdown result = %v", got)
	}
	if got := m.State(); got != StateStopped {
		t.Fatalf("state = %s, want stopped", got)
	}
}

func TestRunAndShutdown(t *testing.T) {
	m := New()
	if err := m.Configure(); err != nil {
		t.Fatal(err)
	}
	if _, owner, err := m.BeginBoot(); err != nil || !owner {
		t.Fatalf("BeginBoot = %v, owner=%v", err, owner)
	}
	m.FinishBoot(nil)

	if err := m.BeginRun(); err != nil {
		t.Fatalf("BeginRun: %v", err)
	}
	if got := m.State(); got != StateRunning {
		t.Fatalf("state = %s, want running", got)
	}

	wait, owner, err := m.BeginShutdown()
	if err != nil {
		t.Fatal(err)
	}
	if !owner {
		t.Fatal("expected shutdown owner")
	}
	if got := m.State(); got != StateStopping {
		t.Fatalf("state = %s, want stopping", got)
	}
	m.FinishShutdown(nil)
	if got := <-wait; got != nil {
		t.Fatalf("shutdown result = %v", got)
	}
	if got := m.State(); got != StateStopped {
		t.Fatalf("state = %s, want stopped", got)
	}
}

func TestFailFromRunning(t *testing.T) {
	m := New()
	if err := m.Configure(); err != nil {
		t.Fatal(err)
	}
	if _, owner, err := m.BeginBoot(); err != nil || !owner {
		t.Fatalf("BeginBoot = %v, owner=%v", err, owner)
	}
	m.FinishBoot(nil)
	if err := m.BeginRun(); err != nil {
		t.Fatal(err)
	}
	m.Fail(errors.New("server error"))
	if got := m.State(); got != StateFailed {
		t.Fatalf("state = %s, want failed", got)
	}
	wait, owner, err := m.BeginShutdown()
	if err != nil {
		t.Fatal(err)
	}
	if !owner {
		t.Fatal("expected shutdown owner")
	}
	m.FinishShutdown(nil)
	if got := <-wait; got != nil {
		t.Fatalf("shutdown result = %v", got)
	}
	if got := m.State(); got != StateFailed {
		t.Fatalf("state = %s, want failed", got)
	}
}

func TestShutdownDuringBootRejected(t *testing.T) {
	m := New()
	if err := m.Configure(); err != nil {
		t.Fatal(err)
	}
	if _, owner, err := m.BeginBoot(); err != nil || !owner {
		t.Fatalf("BeginBoot = %v, owner=%v", err, owner)
	}
	if _, _, err := m.BeginShutdown(); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("BeginShutdown error = %v, want ErrInvalidState", err)
	}
	m.FinishBoot(nil)
	if got := m.State(); got != StateReady {
		t.Fatalf("state = %s, want ready", got)
	}
}
