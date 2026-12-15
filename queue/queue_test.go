package queue_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baibanser/modra/queue"
)

type memDriver struct {
	mu       sync.Mutex
	jobs     map[string]*queue.Job
	status   map[string]string
	order    []string
	idempMap map[string]string
}

func newMemDriver() *memDriver {
	return &memDriver{
		jobs:     make(map[string]*queue.Job),
		status:   make(map[string]string),
		idempMap: make(map[string]string),
	}
}

func cloneJob(job *queue.Job) *queue.Job {
	cp := *job
	cp.Payload = append([]byte(nil), job.Payload...)
	cp.Headers = make(map[string]string, len(job.Headers))
	for k, v := range job.Headers {
		cp.Headers[k] = v
	}
	return &cp
}

func (d *memDriver) Enqueue(ctx context.Context, job *queue.Job) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if job.IdempotencyKey != "" {
		if id, ok := d.idempMap[job.IdempotencyKey]; ok {
			return id, nil
		}
	}
	d.jobs[job.ID] = cloneJob(job)
	d.status[job.ID] = "pending"
	d.order = append(d.order, job.ID)
	if job.IdempotencyKey != "" {
		d.idempMap[job.IdempotencyKey] = job.ID
	}
	return job.ID, nil
}

func (d *memDriver) Reserve(ctx context.Context, queues []string, lease time.Duration, workerID string) (*queue.Job, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, id := range d.order {
		if d.status[id] != "pending" {
			continue
		}
		job := d.jobs[id]
		okQueue := false
		for _, name := range queues {
			if job.Queue == name {
				okQueue = true
				break
			}
		}
		if !okQueue || job.AvailableAt.After(time.Now()) {
			continue
		}
		job.Attempts++
		d.status[id] = "reserved"
		return cloneJob(job), nil
	}
	return nil, queue.ErrNoJob
}

func (d *memDriver) Ack(ctx context.Context, job *queue.Job) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.status[job.ID] = "done"
	return nil
}

func (d *memDriver) Retry(ctx context.Context, job *queue.Job, availableAt time.Time, lastError string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	stored := d.jobs[job.ID]
	stored.AvailableAt = availableAt
	stored.LastError = lastError
	d.status[job.ID] = "pending"
	return nil
}

func (d *memDriver) DeadLetter(ctx context.Context, job *queue.Job, lastError string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	stored := d.jobs[job.ID]
	stored.LastError = lastError
	d.status[job.ID] = "dead"
	return nil
}

func (d *memDriver) Release(ctx context.Context, job *queue.Job) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	stored := d.jobs[job.ID]
	if stored.Attempts > 0 {
		stored.Attempts--
	}
	stored.AvailableAt = time.Now()
	d.status[job.ID] = "pending"
	return nil
}

func (d *memDriver) DeadLetters(ctx context.Context, queueName string, limit int) ([]queue.Job, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []queue.Job
	for _, id := range d.order {
		if d.status[id] == "dead" {
			out = append(out, *cloneJob(d.jobs[id]))
		}
	}
	return out, nil
}

func (d *memDriver) state(id string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.status[id]
}

func TestEnqueueOptionsDefaults(t *testing.T) {
	opts := queue.NewEnqueueOptions()
	if opts.Queue != queue.DefaultQueue || opts.MaxAttempts != queue.DefaultMaxAttempts || opts.Timeout != queue.DefaultTimeout {
		t.Fatalf("defaults = %#v", opts)
	}
	opts = queue.NewEnqueueOptions(
		queue.WithQueue("critical"),
		queue.WithDelay(time.Minute),
		queue.WithMaxAttempts(3),
		queue.WithTimeout(5*time.Second),
		queue.WithIdempotencyKey("key"),
		queue.WithHeaders(map[string]string{"x": "1"}),
	)
	if opts.Queue != "critical" || opts.Delay != time.Minute || opts.MaxAttempts != 3 ||
		opts.Timeout != 5*time.Second || opts.IdempotencyKey != "key" || opts.Headers["x"] != "1" {
		t.Fatalf("options = %#v", opts)
	}
	if _, err := queue.New(nil).Enqueue(context.Background(), "job", nil); !errors.Is(err, queue.ErrNilDriver) {
		t.Fatalf("nil driver err = %v", err)
	}
}

func TestWorkerSuccessRetryAndDeadLetter(t *testing.T) {
	ctx := context.Background()
	driver := newMemDriver()
	q := queue.New(driver)
	worker := queue.NewWorker(q, queue.WithPollInterval(time.Millisecond), queue.WithRetryDelay(func(int) time.Duration { return 0 }))
	success := make(chan string, 1)
	if err := worker.Handle("ok", func(ctx context.Context, job *queue.Job) error {
		success <- string(job.Payload)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := worker.Handle("ok", func(context.Context, *queue.Job) error { return nil }); err == nil {
		t.Fatal("duplicate handler accepted")
	}
	if err := worker.Handle("fail", func(ctx context.Context, job *queue.Job) error {
		return errors.New("boom")
	}); err != nil {
		t.Fatal(err)
	}

	id, err := q.Enqueue(ctx, "ok", []byte("payload"))
	if err != nil {
		t.Fatal(err)
	}
	processed, err := worker.RunOnce(ctx)
	if err != nil || processed != 1 {
		t.Fatalf("RunOnce = %d, %v", processed, err)
	}
	if got := <-success; got != "payload" {
		t.Fatalf("payload = %q", got)
	}
	if got := driver.state(id); got != "done" {
		t.Fatalf("state = %q", got)
	}
	if processed, err := worker.RunOnce(ctx); err != nil || processed != 0 {
		t.Fatalf("empty RunOnce = %d, %v", processed, err)
	}

	id2, err := q.Enqueue(ctx, "fail", nil, queue.WithMaxAttempts(2))
	if err != nil {
		t.Fatal(err)
	}
	if processed, err := worker.RunOnce(ctx); err != nil || processed != 1 {
		t.Fatalf("first fail RunOnce = %d, %v", processed, err)
	}
	if got := driver.state(id2); got != "pending" {
		t.Fatalf("state after retry = %q", got)
	}
	if processed, err := worker.RunOnce(ctx); err != nil || processed != 1 {
		t.Fatalf("second fail RunOnce = %d, %v", processed, err)
	}
	if got := driver.state(id2); got != "dead" {
		t.Fatalf("state after dead = %q", got)
	}
	dead, err := driver.DeadLetters(ctx, queue.DefaultQueue, 10)
	if err != nil || len(dead) != 1 || dead[0].ID != id2 || dead[0].LastError != "boom" {
		t.Fatalf("dead letters = %#v, %v", dead, err)
	}
}

func TestWorkerUnknownHandlerAndTimeout(t *testing.T) {
	ctx := context.Background()
	driver := newMemDriver()
	worker := queue.NewWorker(queue.New(driver), queue.WithRetryDelay(func(int) time.Duration { return 0 }))
	if err := worker.Handle("slow", func(ctx context.Context, job *queue.Job) error {
		<-ctx.Done()
		return ctx.Err()
	}); err != nil {
		t.Fatal(err)
	}
	unknownID, err := queue.New(driver).Enqueue(ctx, "missing", nil)
	if err != nil {
		t.Fatal(err)
	}
	if processed, err := worker.RunOnce(ctx); err != nil || processed != 1 {
		t.Fatalf("unknown RunOnce = %d, %v", processed, err)
	}
	if got := driver.state(unknownID); got != "dead" {
		t.Fatalf("unknown state = %q", got)
	}

	q := queue.New(driver)
	if _, err := q.Enqueue(ctx, "slow", nil, queue.WithTimeout(15*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if processed, err := worker.RunOnce(ctx); err != nil || processed != 1 {
		t.Fatalf("timeout RunOnce = %d, %v", processed, err)
	}
	driver.mu.Lock()
	var timedOut *queue.Job
	for _, id := range driver.order {
		if driver.jobs[id].Name == "slow" {
			timedOut = driver.jobs[id]
		}
	}
	driver.mu.Unlock()
	if timedOut == nil || timedOut.LastError != context.DeadlineExceeded.Error() || driver.state(timedOut.ID) != "pending" {
		t.Fatalf("timeout job = %#v", timedOut)
	}
}

func TestWorkerGracefulShutdownReleasesJob(t *testing.T) {
	driver := newMemDriver()
	q := queue.New(driver)
	worker := queue.NewWorker(q, queue.WithPollInterval(time.Millisecond))
	started := make(chan struct{})
	release := make(chan struct{})
	if err := worker.Handle("wait", func(ctx context.Context, job *queue.Job) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}); err != nil {
		t.Fatal(err)
	}
	id, err := q.Enqueue(context.Background(), "wait", nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not start")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
	close(release)
	if got := driver.state(id); got != "pending" {
		t.Fatalf("released state = %q", got)
	}
	driver.mu.Lock()
	attempts := driver.jobs[id].Attempts
	driver.mu.Unlock()
	if attempts != 0 {
		t.Fatalf("released attempts = %d", attempts)
	}
}

func TestWorkerHandlerGetsJobCopyAndPanicRecovery(t *testing.T) {
	ctx := context.Background()
	driver := newMemDriver()
	q := queue.New(driver)
	worker := queue.NewWorker(q, queue.WithPollInterval(time.Millisecond), queue.WithRetryDelay(func(int) time.Duration { return 0 }))

	if err := worker.Handle("mutate", func(ctx context.Context, job *queue.Job) error {
		job.ID = "other"
		job.Attempts = 999
		job.Headers["x"] = "changed"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	id, err := q.Enqueue(ctx, "mutate", nil, queue.WithHeaders(map[string]string{"x": "1"}))
	if err != nil {
		t.Fatal(err)
	}
	if processed, err := worker.RunOnce(ctx); err != nil || processed != 1 {
		t.Fatalf("mutate RunOnce = %d, %v", processed, err)
	}
	if got := driver.state(id); got != "done" {
		t.Fatalf("original job state = %q, want done", got)
	}
	if driver.state("other") == "done" {
		t.Fatal("handler mutation changed driver target job")
	}

	if err := worker.Handle("panic", func(context.Context, *queue.Job) error {
		panic("boom")
	}); err != nil {
		t.Fatal(err)
	}
	panicID, err := q.Enqueue(ctx, "panic", nil, queue.WithMaxAttempts(1))
	if err != nil {
		t.Fatal(err)
	}
	if processed, err := worker.RunOnce(ctx); err != nil || processed != 1 {
		t.Fatalf("panic RunOnce = %d, %v", processed, err)
	}
	if got := driver.state(panicID); got != "dead" {
		t.Fatalf("panic job state = %q, want dead", got)
	}
	dead, err := driver.DeadLetters(ctx, queue.DefaultQueue, 10)
	if err != nil {
		t.Fatal(err)
	}
	foundPanic := false
	for _, job := range dead {
		if job.ID == panicID {
			foundPanic = true
			if !strings.Contains(job.LastError, "handler panic") {
				t.Fatalf("panic last error = %q", job.LastError)
			}
		}
	}
	if !foundPanic {
		t.Fatalf("panic job missing from dead letters: %#v", dead)
	}
}

func TestWorkerConcurrency(t *testing.T) {
	driver := newMemDriver()
	q := queue.New(driver)
	worker := queue.NewWorker(q, queue.WithConcurrency(4), queue.WithPollInterval(time.Millisecond))
	var mu sync.Mutex
	seen := make(map[string]bool)
	if err := worker.Handle("work", func(ctx context.Context, job *queue.Job) error {
		mu.Lock()
		if seen[job.ID] {
			t.Errorf("job %s processed twice", job.ID)
		}
		seen[job.ID] = true
		mu.Unlock()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 12; i++ {
		if _, err := q.Enqueue(context.Background(), "work", []byte{byte(i)}); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx) }()
	deadline := time.After(3 * time.Second)
	for {
		mu.Lock()
		n := len(seen)
		mu.Unlock()
		if n == 12 {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("processed %d jobs, want 12", n)
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run: %v", err)
	}
}
