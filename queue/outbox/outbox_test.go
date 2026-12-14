package outbox_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/modra-framework/modra/database"
	"github.com/modra-framework/modra/database/migration"
	"github.com/modra-framework/modra/queue"
	"github.com/modra-framework/modra/queue/outbox"
	"github.com/modra-framework/modra/queue/postgres"
	"github.com/modra-framework/modra/testkit"
)

type fixture struct {
	db     *database.DB
	driver *postgres.Driver
	queue  *queue.Queue
	outbox *outbox.Outbox
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db := testkit.NewDB(t)
	ctx := context.Background()
	migrations := append(append([]migration.Migration{}, postgres.Migrations()...), outbox.Migrations()...)
	if err := migration.NewRunner(db).Up(ctx, migration.Source{Module: "queue", Migrations: migrations}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	driver := postgres.New(db)
	q := queue.New(driver)
	o := outbox.New(db, q)
	if _, err := db.Exec(ctx, `CREATE TABLE outbox_items (id int PRIMARY KEY, name text NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	return &fixture{db: db, driver: driver, queue: q, outbox: o}
}

func TestOutboxCommitRelayCleanup(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	tx, err := f.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO outbox_items (id, name) VALUES (1, 'created')`); err != nil {
		t.Fatal(err)
	}
	if err := f.outbox.EnqueueTx(ctx, tx, "notify", []byte("payload"),
		queue.WithIdempotencyKey("item-1"), queue.WithHeaders(map[string]string{"x-trace": "abc"})); err != nil {
		t.Fatalf("EnqueueTx: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	// Not visible in the queue before relay.
	if _, err := f.driver.Reserve(ctx, []string{"default"}, time.Minute, "w"); !errors.Is(err, queue.ErrNoJob) {
		t.Fatalf("queue should be empty before relay: %v", err)
	}
	published, err := f.outbox.RelayOnce(ctx, 10)
	if err != nil || published != 1 {
		t.Fatalf("RelayOnce = %d, %v", published, err)
	}
	job, err := f.driver.Reserve(ctx, []string{"default"}, time.Minute, "w")
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if job.Name != "notify" || string(job.Payload) != "payload" || job.IdempotencyKey != "item-1" || job.Headers["x-trace"] != "abc" {
		t.Fatalf("relayed job = %#v", job)
	}
	_ = f.driver.Ack(ctx, job)

	var publishedAt *time.Time
	if err := f.db.QueryRow(ctx, `SELECT published_at FROM modra_outbox`).Scan(&publishedAt); err != nil || publishedAt == nil {
		t.Fatalf("published_at = %v, %v", publishedAt, err)
	}
	removed, err := f.outbox.Cleanup(ctx, time.Now().Add(time.Hour))
	if err != nil || removed != 1 {
		t.Fatalf("Cleanup = %d, %v", removed, err)
	}
}

func TestOutboxRollbackDoesNotPublish(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	tx, err := f.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO outbox_items (id, name) VALUES (2, 'rolled')`); err != nil {
		t.Fatal(err)
	}
	if err := f.outbox.EnqueueTx(ctx, tx, "notify", nil); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	published, err := f.outbox.RelayOnce(ctx, 10)
	if err != nil || published != 0 {
		t.Fatalf("RelayOnce after rollback = %d, %v", published, err)
	}
	var rows int
	if err := f.db.QueryRow(ctx, `SELECT count(*) FROM modra_outbox`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("outbox rows = %d, %v", rows, err)
	}
}

func TestOutboxPublishFailureRetained(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	bad := outbox.New(f.db, queue.New(nil))
	tx, err := f.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := bad.EnqueueTx(ctx, tx, "notify", nil); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	published, err := bad.RelayOnce(ctx, 10)
	if err == nil || published != 0 {
		t.Fatalf("RelayOnce = %d, %v; want error", published, err)
	}
	var attempts int
	var lastError *string
	var publishedAt *time.Time
	if err := f.db.QueryRow(ctx, `SELECT attempts, last_error, published_at FROM modra_outbox`).Scan(&attempts, &lastError, &publishedAt); err != nil {
		t.Fatal(err)
	}
	if attempts != 1 || lastError == nil || *lastError == "" || publishedAt != nil {
		t.Fatalf("outbox row attempts=%d lastError=%v publishedAt=%v", attempts, lastError, publishedAt)
	}
}

func TestOutboxConcurrentRelay(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	tx, err := f.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	const total = 5
	for i := 0; i < total; i++ {
		if _, err := tx.Exec(ctx, `INSERT INTO outbox_items (id, name) VALUES ($1, 'x')`, i+1); err != nil {
			t.Fatal(err)
		}
		if err := f.outbox.EnqueueTx(ctx, tx, "notify", []byte{byte(i)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	counts := make([]int, 2)
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			counts[i], errs[i] = f.outbox.RelayOnce(ctx, 3)
		}(i)
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("relay errors = %v, %v", errs[0], errs[1])
	}
	if counts[0]+counts[1] != total {
		t.Fatalf("published counts = %v, total should be %d", counts, total)
	}
	var published int
	if err := f.db.QueryRow(ctx, `SELECT count(*) FROM modra_outbox WHERE published_at IS NOT NULL`).Scan(&published); err != nil || published != total {
		t.Fatalf("published rows = %d, %v", published, err)
	}
}
