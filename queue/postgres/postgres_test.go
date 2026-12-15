package postgres_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baibanser/modra/database"
	"github.com/baibanser/modra/database/migration"
	"github.com/baibanser/modra/queue"
	"github.com/baibanser/modra/queue/postgres"
	"github.com/baibanser/modra/testkit"
)

func setupQueue(t *testing.T) (*database.DB, *postgres.Driver, *queue.Queue) {
	t.Helper()
	db := testkit.NewDB(t)
	runner := migration.NewRunner(db)
	if err := runner.Up(context.Background(), migration.Source{
		Module:     "queue",
		Migrations: postgres.Migrations(),
	}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	driver := postgres.New(db)
	return db, driver, queue.New(driver)
}

func TestEnqueueReserveAckAndIdempotency(t *testing.T) {
	ctx := context.Background()
	db, driver, q := setupQueue(t)

	id, err := q.Enqueue(ctx, "email", []byte("hello"), queue.WithTimeout(5*time.Second), queue.WithMaxAttempts(3))
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if id == "" {
		t.Fatal("empty id")
	}
	job, err := driver.Reserve(ctx, []string{"default"}, time.Minute, "w1")
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if job.ID != id || job.Name != "email" || string(job.Payload) != "hello" || job.Attempts != 1 || job.MaxAttempts != 3 || job.Timeout != 5*time.Second {
		t.Fatalf("reserved = %#v", job)
	}
	if _, err := driver.Reserve(ctx, []string{"default"}, time.Minute, "w1"); !errors.Is(err, queue.ErrNoJob) {
		t.Fatalf("second Reserve err = %v, want ErrNoJob", err)
	}
	if err := driver.Ack(ctx, job); err != nil {
		t.Fatalf("Ack: %v", err)
	}
	if _, err := driver.Reserve(ctx, []string{"default"}, time.Minute, "w1"); !errors.Is(err, queue.ErrNoJob) {
		t.Fatalf("Reserve after Ack err = %v, want ErrNoJob", err)
	}

	// Delayed jobs are not reservable until due.
	delayedID, err := q.Enqueue(ctx, "delayed", nil, queue.WithDelay(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := driver.Reserve(ctx, []string{"default"}, time.Minute, "w1"); !errors.Is(err, queue.ErrNoJob) {
		t.Fatalf("delayed Reserve err = %v, want ErrNoJob", err)
	}
	if _, err := db.Exec(ctx, `UPDATE modra_jobs SET available_at = now() WHERE id = $1`, delayedID); err != nil {
		t.Fatal(err)
	}
	delayedJob, err := driver.Reserve(ctx, []string{"default"}, time.Minute, "w1")
	if err != nil || delayedJob.ID != delayedID {
		t.Fatalf("delayed job = %#v, %v", delayedJob, err)
	}
	_ = driver.Ack(ctx, delayedJob)

	// Idempotency keys deduplicate enqueues.
	first, err := q.Enqueue(ctx, "dedupe", []byte("a"), queue.WithIdempotencyKey("same-key"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := q.Enqueue(ctx, "dedupe", []byte("b"), queue.WithIdempotencyKey("same-key"))
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("idempotent ids = %q, %q", first, second)
	}
	var count int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM modra_jobs WHERE idempotency_key = 'same-key'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("idempotency row count = %d, %v", count, err)
	}
}

func TestLeaseRecovery(t *testing.T) {
	ctx := context.Background()
	db, driver, q := setupQueue(t)
	id, err := q.Enqueue(ctx, "job", nil)
	if err != nil {
		t.Fatal(err)
	}
	first, err := driver.Reserve(ctx, []string{"default"}, time.Minute, "w1")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != id {
		t.Fatalf("reserved = %#v", first)
	}
	if _, err := driver.Reserve(ctx, []string{"default"}, time.Minute, "w2"); !errors.Is(err, queue.ErrNoJob) {
		t.Fatalf("lease should block second reserve: %v", err)
	}
	if _, err := db.Exec(ctx, `UPDATE modra_jobs SET locked_until = now() - interval '1 second' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	reclaimed, err := driver.Reserve(ctx, []string{"default"}, time.Minute, "w2")
	if err != nil {
		t.Fatalf("reclaim: %v", err)
	}
	if reclaimed.ID != id || reclaimed.Attempts != 2 {
		t.Fatalf("reclaimed = %#v", reclaimed)
	}
	if err := driver.Ack(ctx, reclaimed); err != nil {
		t.Fatal(err)
	}
}

func TestReserveLeaseCoversTimeout(t *testing.T) {
	ctx := context.Background()
	db, driver, q := setupQueue(t)
	id, err := q.Enqueue(ctx, "long", nil, queue.WithTimeout(10*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	job, err := driver.Reserve(ctx, []string{"default"}, 30*time.Second, "w1")
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if job.ID != id {
		t.Fatalf("reserved id = %q, want %q", job.ID, id)
	}
	var lockedUntil time.Time
	var workerID string
	if err := db.QueryRow(ctx, `SELECT locked_until, worker_id FROM modra_jobs WHERE id = $1`, id).Scan(&lockedUntil, &workerID); err != nil {
		t.Fatal(err)
	}
	if lockedUntil.Before(time.Now().Add(9 * time.Minute)) {
		t.Fatalf("locked_until = %v, want lease covering timeout", lockedUntil)
	}
	if workerID != "w1" {
		t.Fatalf("worker_id = %q, want w1", workerID)
	}
	if err := driver.Ack(ctx, job); err != nil {
		t.Fatal(err)
	}
}

func TestLeaseFencingRejectsStaleOwner(t *testing.T) {
	ctx := context.Background()
	db, driver, q := setupQueue(t)
	id, err := q.Enqueue(ctx, "fenced", nil)
	if err != nil {
		t.Fatal(err)
	}
	first, err := driver.Reserve(ctx, []string{"default"}, time.Minute, "w1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `UPDATE modra_jobs SET locked_until = now() - interval '1 second' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	second, err := driver.Reserve(ctx, []string{"default"}, time.Minute, "w2")
	if err != nil {
		t.Fatalf("reserve w2: %v", err)
	}
	if second.ID != id || second.Attempts != 2 {
		t.Fatalf("second = %#v", second)
	}
	if err := driver.Ack(ctx, first); err == nil || !strings.Contains(err.Error(), "lease lost") {
		t.Fatalf("stale Ack err = %v, want lease lost", err)
	}
	if err := driver.Retry(ctx, first, time.Now(), "stale"); err == nil || !strings.Contains(err.Error(), "lease lost") {
		t.Fatalf("stale Retry err = %v, want lease lost", err)
	}
	if err := driver.DeadLetter(ctx, first, "stale"); err == nil || !strings.Contains(err.Error(), "lease lost") {
		t.Fatalf("stale DeadLetter err = %v, want lease lost", err)
	}
	if err := driver.Release(ctx, first); err == nil || !strings.Contains(err.Error(), "lease lost") {
		t.Fatalf("stale Release err = %v, want lease lost", err)
	}
	var status string
	var attempts int
	if err := db.QueryRow(ctx, `SELECT status, attempts FROM modra_jobs WHERE id = $1`, id).Scan(&status, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "reserved" || attempts != 2 {
		t.Fatalf("state after stale calls = %q attempts=%d", status, attempts)
	}
	if err := driver.Ack(ctx, second); err != nil {
		t.Fatalf("new owner Ack: %v", err)
	}
	if err := db.QueryRow(ctx, `SELECT status FROM modra_jobs WHERE id = $1`, id).Scan(&status); err != nil || status != "done" {
		t.Fatalf("final status = %q, %v", status, err)
	}
}

func TestMigrationsUpgradeFromV001(t *testing.T) {
	ctx := context.Background()
	db := testkit.NewDB(t)
	runner := migration.NewRunner(db)
	migrations := postgres.Migrations()
	if len(migrations) < 2 {
		t.Fatalf("Migrations() returned %d entries, want >= 2", len(migrations))
	}
	if err := runner.Up(ctx, migration.Source{Module: "queue", Migrations: migrations[:1]}); err != nil {
		t.Fatalf("apply 001: %v", err)
	}
	if err := runner.Up(ctx, migration.Source{Module: "queue", Migrations: migrations}); err != nil {
		t.Fatalf("upgrade to latest: %v", err)
	}
	driver := postgres.New(db)
	q := queue.New(driver)
	id, err := q.Enqueue(ctx, "after-upgrade", nil)
	if err != nil {
		t.Fatal(err)
	}
	job, err := driver.Reserve(ctx, []string{"default"}, time.Minute, "w1")
	if err != nil || job.ID != id {
		t.Fatalf("reserve after upgrade = %#v, %v", job, err)
	}
	if err := driver.Ack(ctx, job); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerRetryDeadLetterAndTimeout(t *testing.T) {
	ctx := context.Background()
	db, driver, q := setupQueue(t)
	worker := queue.NewWorker(q, queue.WithPollInterval(time.Millisecond), queue.WithRetryDelay(func(int) time.Duration { return 0 }))
	if err := worker.Handle("fail", func(context.Context, *queue.Job) error { return errors.New("boom") }); err != nil {
		t.Fatal(err)
	}
	if err := worker.Handle("slow", func(ctx context.Context, job *queue.Job) error {
		<-ctx.Done()
		return ctx.Err()
	}); err != nil {
		t.Fatal(err)
	}

	failID, err := q.Enqueue(ctx, "fail", nil, queue.WithMaxAttempts(2))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		processed, err := worker.RunOnce(ctx)
		if err != nil || processed != 1 {
			t.Fatalf("RunOnce(%d) = %d, %v", i, processed, err)
		}
	}
	var status string
	if err := db.QueryRow(ctx, `SELECT status FROM modra_jobs WHERE id = $1`, failID).Scan(&status); err != nil || status != "dead" {
		t.Fatalf("status = %q, %v", status, err)
	}
	dead, err := driver.DeadLetters(ctx, "default", 10)
	if err != nil || len(dead) != 1 || dead[0].ID != failID || dead[0].LastError != "boom" {
		t.Fatalf("dead = %#v, %v", dead, err)
	}

	slowID, err := q.Enqueue(ctx, "slow", nil, queue.WithTimeout(20*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	if processed, err := worker.RunOnce(ctx); err != nil || processed != 1 {
		t.Fatalf("slow RunOnce = %d, %v", processed, err)
	}
	var slowStatus, lastError string
	if err := db.QueryRow(ctx, `SELECT status, COALESCE(last_error, '') FROM modra_jobs WHERE id = $1`, slowID).Scan(&slowStatus, &lastError); err != nil {
		t.Fatal(err)
	}
	if slowStatus != "pending" || lastError != context.DeadlineExceeded.Error() {
		t.Fatalf("slow job = %q, %q", slowStatus, lastError)
	}
}

func TestWorkerConcurrentRunAndGracefulRelease(t *testing.T) {
	ctx := context.Background()
	db, driver, q := setupQueue(t)
	worker := queue.NewWorker(q, queue.WithConcurrency(4), queue.WithPollInterval(time.Millisecond))
	var mu sync.Mutex
	seen := make(map[string]bool)
	doneCh := make(chan struct{}, 20)
	if err := worker.Handle("work", func(ctx context.Context, job *queue.Job) error {
		mu.Lock()
		if seen[job.ID] {
			t.Errorf("duplicate execution of %s", job.ID)
		}
		seen[job.ID] = true
		mu.Unlock()
		doneCh <- struct{}{}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 12; i++ {
		if _, err := q.Enqueue(ctx, "work", nil); err != nil {
			t.Fatal(err)
		}
	}
	runCtx, cancel := context.WithCancel(ctx)
	runDone := make(chan error, 1)
	go func() { runDone <- worker.Run(runCtx) }()
	for i := 0; i < 12; i++ {
		select {
		case <-doneCh:
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for job %d", i)
		}
	}
	cancel()
	if err := <-runDone; err != nil {
		t.Fatalf("Run: %v", err)
	}
	var done int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM modra_jobs WHERE status = 'done'`).Scan(&done); err != nil || done != 12 {
		t.Fatalf("done jobs = %d, %v", done, err)
	}

	// Graceful cancellation releases in-flight jobs without consuming attempts.
	releaseWorker := queue.NewWorker(q, queue.WithPollInterval(time.Millisecond))
	started := make(chan struct{})
	if err := releaseWorker.Handle("block", func(ctx context.Context, job *queue.Job) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}); err != nil {
		t.Fatal(err)
	}
	blockID, err := q.Enqueue(ctx, "block", nil)
	if err != nil {
		t.Fatal(err)
	}
	graceCtx, graceCancel := context.WithCancel(ctx)
	graceDone := make(chan error, 1)
	go func() { graceDone <- releaseWorker.Run(graceCtx) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("block handler did not start")
	}
	graceCancel()
	if err := <-graceDone; err != nil {
		t.Fatalf("graceful Run: %v", err)
	}
	var attempts int
	var status string
	if err := db.QueryRow(ctx, `SELECT status, attempts FROM modra_jobs WHERE id = $1`, blockID).Scan(&status, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || attempts != 0 {
		t.Fatalf("released job status=%q attempts=%d", status, attempts)
	}
	_ = driver
}
