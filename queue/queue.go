// Package queue provides a durable job queue abstraction and worker runtime.
package queue

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/baibanser/modra/observability"
)

const (
	DefaultQueue       = "default"
	DefaultMaxAttempts = 5
	DefaultTimeout     = 30 * time.Second
	DefaultLease       = 30 * time.Second
	DefaultPoll        = 500 * time.Millisecond
)

var (
	// ErrNilDriver is returned when New is called without a driver.
	ErrNilDriver = errors.New("queue: nil driver")
	// ErrNoJob is returned by Driver.Reserve when no job is available.
	ErrNoJob = errors.New("queue: no job available")
	// ErrInvalidJob is returned for an empty job name or nil queue.
	ErrInvalidJob = errors.New("queue: invalid job")
)

// Job is a queue job envelope.
type Job struct {
	ID             string
	Name           string
	Queue          string
	Payload        []byte
	Headers        map[string]string
	Attempts       int
	MaxAttempts    int
	Timeout        time.Duration
	AvailableAt    time.Time
	CreatedAt      time.Time
	LastError      string
	IdempotencyKey string
}

// EnqueueOptions configures a new job.
type EnqueueOptions struct {
	Queue          string
	Delay          time.Duration
	MaxAttempts    int
	Timeout        time.Duration
	IdempotencyKey string
	Headers        map[string]string
}

// EnqueueOption configures Enqueue.
type EnqueueOption func(*EnqueueOptions)

// WithQueue sets the queue name.
func WithQueue(name string) EnqueueOption {
	return func(o *EnqueueOptions) { o.Queue = name }
}

// WithDelay delays job availability.
func WithDelay(delay time.Duration) EnqueueOption {
	return func(o *EnqueueOptions) { o.Delay = delay }
}

// WithMaxAttempts sets the maximum attempts before dead-lettering.
func WithMaxAttempts(attempts int) EnqueueOption {
	return func(o *EnqueueOptions) { o.MaxAttempts = attempts }
}

// WithTimeout sets the per-attempt handler timeout.
func WithTimeout(timeout time.Duration) EnqueueOption {
	return func(o *EnqueueOptions) { o.Timeout = timeout }
}

// WithIdempotencyKey sets the optional idempotency key.
func WithIdempotencyKey(key string) EnqueueOption {
	return func(o *EnqueueOptions) { o.IdempotencyKey = key }
}

// WithHeaders sets custom job headers.
func WithHeaders(headers map[string]string) EnqueueOption {
	return func(o *EnqueueOptions) {
		if len(headers) == 0 {
			return
		}
		if o.Headers == nil {
			o.Headers = make(map[string]string, len(headers))
		}
		for k, v := range headers {
			o.Headers[k] = v
		}
	}
}

// NewEnqueueOptions applies defaults and options.
func NewEnqueueOptions(opts ...EnqueueOption) EnqueueOptions {
	o := EnqueueOptions{
		Queue:       DefaultQueue,
		MaxAttempts: DefaultMaxAttempts,
		Timeout:     DefaultTimeout,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	if o.Queue == "" {
		o.Queue = DefaultQueue
	}
	if o.MaxAttempts < 1 {
		o.MaxAttempts = DefaultMaxAttempts
	}
	if o.Timeout <= 0 {
		o.Timeout = DefaultTimeout
	}
	if o.Delay < 0 {
		o.Delay = 0
	}
	return o
}

// Handler processes one job. Returning a non-nil error causes a retry or
// dead-letter according to the job's attempt limit.
type Handler func(ctx context.Context, job *Job) error

// Driver persists jobs for a Queue. Implementations must provide at-least-once
// reservation with lease recovery.
type Driver interface {
	Enqueue(ctx context.Context, job *Job) (string, error)
	Reserve(ctx context.Context, queues []string, lease time.Duration, workerID string) (*Job, error)
	Ack(ctx context.Context, job *Job) error
	Retry(ctx context.Context, job *Job, availableAt time.Time, lastError string) error
	DeadLetter(ctx context.Context, job *Job, lastError string) error
	Release(ctx context.Context, job *Job) error
	DeadLetters(ctx context.Context, queueName string, limit int) ([]Job, error)
}

// Option configures a Queue.
type Option func(*Queue)

// WithTelemetry attaches telemetry for enqueue and worker spans/metrics.
func WithTelemetry(telemetry *observability.Telemetry) Option {
	return func(q *Queue) {
		if telemetry != nil {
			q.telemetry = telemetry
		}
	}
}

// Queue is a high-level enqueue facade over a Driver.
type Queue struct {
	driver    Driver
	telemetry *observability.Telemetry
	enqueued  metric.Int64Counter
}

// New creates a Queue. The driver must be non-nil.
func New(driver Driver, opts ...Option) *Queue {
	q := &Queue{driver: driver}
	for _, opt := range opts {
		if opt != nil {
			opt(q)
		}
	}
	counter, _ := q.telemetry.Meter("modra/queue").Int64Counter("queue.jobs.enqueued")
	q.enqueued = counter
	return q
}

// Driver returns the underlying driver.
func (q *Queue) Driver() Driver {
	if q == nil {
		return nil
	}
	return q.driver
}

// Enqueue stores a new job and returns its ID. If a driver supports
// idempotency keys, a duplicate key returns the existing job ID.
func (q *Queue) Enqueue(ctx context.Context, name string, payload []byte, opts ...EnqueueOption) (string, error) {
	if q == nil || q.driver == nil {
		return "", ErrNilDriver
	}
	if name == "" {
		return "", ErrInvalidJob
	}
	if ctx == nil {
		ctx = context.Background()
	}
	eopts := NewEnqueueOptions(opts...)
	now := time.Now()
	headers := make(map[string]string, len(eopts.Headers)+2)
	maps.Copy(headers, eopts.Headers)
	if q.telemetry != nil {
		maps.Copy(headers, q.telemetry.Inject(ctx))
	}
	job := &Job{
		ID:             newID(),
		Name:           name,
		Queue:          eopts.Queue,
		Payload:        append([]byte{}, payload...),
		Headers:        headers,
		Attempts:       0,
		MaxAttempts:    eopts.MaxAttempts,
		Timeout:        eopts.Timeout,
		AvailableAt:    now.Add(eopts.Delay),
		CreatedAt:      now,
		IdempotencyKey: eopts.IdempotencyKey,
	}

	ctx, span := q.telemetry.Tracer("modra/queue").Start(ctx, "queue.publish",
		trace.WithAttributes(
			attribute.String("queue.name", job.Queue),
			attribute.String("job.name", job.Name),
			attribute.String("job.id", job.ID),
		))
	defer span.End()

	id, err := q.driver.Enqueue(ctx, job)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return "", err
	}
	if q.enqueued != nil {
		q.enqueued.Add(ctx, 1, metric.WithAttributes(
			attribute.String("queue.name", job.Queue),
			attribute.String("job.name", job.Name),
		))
	}
	return id, nil
}

// WorkerOption configures a Worker.
type WorkerOption func(*Worker)

// WithConcurrency sets the number of concurrent worker slots.
func WithConcurrency(n int) WorkerOption {
	return func(w *Worker) {
		if n > 0 {
			w.concurrency = n
		}
	}
}

// WithQueues sets the queue names consumed by the worker.
func WithQueues(names ...string) WorkerOption {
	return func(w *Worker) {
		if len(names) > 0 {
			w.queues = append([]string(nil), names...)
		}
	}
}

// WithPollInterval sets the idle polling interval.
func WithPollInterval(d time.Duration) WorkerOption {
	return func(w *Worker) {
		if d > 0 {
			w.pollInterval = d
		}
	}
}

// WithLease sets the reservation lease duration.
func WithLease(d time.Duration) WorkerOption {
	return func(w *Worker) {
		if d > 0 {
			w.lease = d
		}
	}
}

// WithRetryDelay sets the retry backoff function (attempt starts at 1).
func WithRetryDelay(fn func(attempt int) time.Duration) WorkerOption {
	return func(w *Worker) {
		if fn != nil {
			w.retryDelay = fn
		}
	}
}

// WorkerOption WithWorkerTelemetry attaches telemetry.
func WithWorkerTelemetry(telemetry *observability.Telemetry) WorkerOption {
	return func(w *Worker) {
		if telemetry != nil {
			w.telemetry = telemetry
		}
	}
}

// Worker reserves and executes jobs from a Queue.
type Worker struct {
	queue        *Queue
	telemetry    *observability.Telemetry
	concurrency  int
	queues       []string
	pollInterval time.Duration
	lease        time.Duration
	retryDelay   func(attempt int) time.Duration
	workerID     string

	mu       sync.RWMutex
	handlers map[string]Handler

	processed metric.Int64Counter
	duration  metric.Float64Histogram
}

var workerSeq atomic.Uint64

// NewWorker creates a worker for q. Invalid numeric options fall back to
// defaults; handler registration happens through Handle.
func NewWorker(q *Queue, opts ...WorkerOption) *Worker {
	w := &Worker{
		queue:        q,
		concurrency:  1,
		queues:       []string{DefaultQueue},
		pollInterval: DefaultPoll,
		lease:        DefaultLease,
		retryDelay:   DefaultRetryDelay,
		workerID:     fmt.Sprintf("worker-%d", workerSeq.Add(1)),
		handlers:     make(map[string]Handler),
	}
	if q != nil {
		w.telemetry = q.telemetry
	}
	for _, opt := range opts {
		if opt != nil {
			opt(w)
		}
	}
	meter := w.telemetry.Meter("modra/queue")
	w.processed, _ = meter.Int64Counter("queue.jobs.processed")
	w.duration, _ = meter.Float64Histogram("queue.job.duration", metric.WithUnit("s"))
	return w
}

// DefaultRetryDelay returns exponential backoff capped at one minute:
// 1s, 2s, 4s, ... capped at 60s.
func DefaultRetryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	delay := time.Second
	for i := 1; i < attempt; i++ {
		delay *= 2
		if delay >= time.Minute {
			return time.Minute
		}
	}
	return delay
}

// Handle registers a handler for a job name. Duplicate names are rejected.
func (w *Worker) Handle(name string, h Handler) error {
	if name == "" {
		return ErrInvalidJob
	}
	if h == nil {
		return fmt.Errorf("%w: nil handler for %q", ErrInvalidJob, name)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, exists := w.handlers[name]; exists {
		return fmt.Errorf("queue: duplicate handler %q", name)
	}
	w.handlers[name] = h
	return nil
}

func (w *Worker) lookupHandler(name string) (Handler, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	h, ok := w.handlers[name]
	return h, ok
}

// Run consumes jobs until ctx is canceled. On cancellation it stops reserving
// new jobs, waits for in-flight handlers to return, and releases reserved jobs
// that were not completed. Run returns nil after a graceful context cancel.
func (w *Worker) Run(ctx context.Context) error {
	if w == nil || w.queue == nil || w.queue.driver == nil {
		return ErrNilDriver
	}
	if ctx == nil {
		ctx = context.Background()
	}
	reserveCtx, stopReserve := context.WithCancel(ctx)
	defer stopReserve()
	var wg sync.WaitGroup
	errCh := make(chan error, 1)
	report := func(err error) {
		if err == nil {
			return
		}
		select {
		case errCh <- err:
			stopReserve()
		default:
		}
	}
	for i := 0; i < w.concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				if reserveCtx.Err() != nil {
					return
				}
				processed, err := w.processOne(reserveCtx, ctx)
				if err != nil {
					if ctx.Err() != nil {
						return
					}
					report(err)
					return
				}
				if processed {
					continue
				}
				timer := time.NewTimer(w.pollInterval)
				select {
				case <-reserveCtx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
		}()
	}
	wg.Wait()
	select {
	case err := <-errCh:
		return err
	default:
		return nil
	}
}

// RunOnce reserves and processes at most one job. It returns 1 when a job was
// handled, 0 when the queue was empty.
func (w *Worker) RunOnce(ctx context.Context) (int, error) {
	if w == nil || w.queue == nil || w.queue.driver == nil {
		return 0, ErrNilDriver
	}
	if ctx == nil {
		ctx = context.Background()
	}
	processed, err := w.processOne(ctx, ctx)
	if err != nil {
		return 0, err
	}
	if processed {
		return 1, nil
	}
	return 0, nil
}

func (w *Worker) processOne(reserveCtx, baseCtx context.Context) (bool, error) {
	job, err := w.queue.driver.Reserve(reserveCtx, w.queues, w.lease, w.workerID)
	if err != nil {
		if errors.Is(err, ErrNoJob) {
			return false, nil
		}
		return false, err
	}
	if job == nil {
		return false, nil
	}
	if job.Attempts > job.MaxAttempts {
		lastErr := "queue: lease expired after maximum attempts"
		if err := storeCall(baseCtx, func(sc context.Context) error { return w.queue.driver.DeadLetter(sc, job, lastErr) }); err != nil {
			return true, err
		}
		w.record(baseCtx, job, "dead", 0)
		return true, nil
	}

	start := time.Now()
	execCtx := baseCtx
	if w.telemetry != nil {
		execCtx = w.telemetry.Extract(execCtx, job.Headers)
	}
	execCtx, span := w.telemetry.Tracer("modra/queue").Start(execCtx, "queue.process",
		trace.WithAttributes(
			attribute.String("queue.name", job.Queue),
			attribute.String("job.name", job.Name),
			attribute.String("job.id", job.ID),
			attribute.Int("job.attempt", job.Attempts),
		))
	defer span.End()

	handler, ok := w.lookupHandler(job.Name)
	if !ok {
		lastErr := ErrUnknownHandler(job.Name).Error()
		if err := storeCall(baseCtx, func(sc context.Context) error { return w.queue.driver.DeadLetter(sc, job, lastErr) }); err != nil {
			return true, err
		}
		w.record(baseCtx, job, "dead", time.Since(start))
		span.RecordError(ErrUnknownHandler(job.Name))
		span.SetStatus(codes.Error, lastErr)
		return true, nil
	}

	timeout := job.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	handlerCtx, cancelHandler := context.WithTimeout(execCtx, timeout)
	runErr := callHandler(handlerCtx, handler, cloneJob(job))
	cancelHandler()

	switch {
	case runErr == nil:
		if err := storeCall(baseCtx, func(sc context.Context) error { return w.queue.driver.Ack(sc, job) }); err != nil {
			return true, err
		}
		w.record(baseCtx, job, "success", time.Since(start))
		return true, nil
	case baseCtx.Err() != nil && errors.Is(runErr, context.Canceled):
		// Worker is shutting down: return the job to the queue without
		// consuming an attempt.
		if err := storeCall(baseCtx, func(sc context.Context) error { return w.queue.driver.Release(sc, job) }); err != nil {
			return true, err
		}
		w.record(baseCtx, job, "released", time.Since(start))
		span.RecordError(runErr)
		return true, nil
	case job.Attempts >= job.MaxAttempts:
		if err := storeCall(baseCtx, func(sc context.Context) error { return w.queue.driver.DeadLetter(sc, job, runErr.Error()) }); err != nil {
			return true, err
		}
		w.record(baseCtx, job, "dead", time.Since(start))
		span.RecordError(runErr)
		span.SetStatus(codes.Error, runErr.Error())
		return true, nil
	default:
		delay := w.retryDelay(job.Attempts)
		next := time.Now().Add(delay)
		if err := storeCall(baseCtx, func(sc context.Context) error { return w.queue.driver.Retry(sc, job, next, runErr.Error()) }); err != nil {
			return true, err
		}
		w.record(baseCtx, job, "retry", time.Since(start))
		span.RecordError(runErr)
		span.SetStatus(codes.Error, runErr.Error())
		return true, nil
	}
}

func cloneJob(job *Job) *Job {
	if job == nil {
		return nil
	}
	cp := *job
	cp.Payload = append([]byte(nil), job.Payload...)
	cp.Headers = make(map[string]string, len(job.Headers))
	for k, v := range job.Headers {
		cp.Headers[k] = v
	}
	return &cp
}

func callHandler(ctx context.Context, handler Handler, job *Job) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("queue: handler panic: %v", recovered)
		}
	}()
	return handler(ctx, job)
}

// ErrUnknownHandler reports a job with no registered handler.
type ErrUnknownHandler string

// Error implements error.
func (e ErrUnknownHandler) Error() string {
	return fmt.Sprintf("queue: no handler registered for job %q", string(e))
}

func storeCall(ctx context.Context, fn func(context.Context) error) error {
	storeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return fn(storeCtx)
}

func (w *Worker) record(ctx context.Context, job *Job, status string, elapsed time.Duration) {
	if w.processed != nil {
		w.processed.Add(ctx, 1, metric.WithAttributes(
			attribute.String("queue.name", job.Queue),
			attribute.String("job.name", job.Name),
			attribute.String("status", status),
		))
	}
	if w.duration != nil {
		w.duration.Record(ctx, elapsed.Seconds(), metric.WithAttributes(
			attribute.String("queue.name", job.Queue),
			attribute.String("job.name", job.Name),
			attribute.String("status", status),
		))
	}
}

func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("%d", time.Now().UnixNano())
}
