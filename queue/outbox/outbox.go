// Package outbox implements a transactional outbox for queue jobs.
package outbox

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/modra-framework/modra/database"
	"github.com/modra-framework/modra/database/migration"
	"github.com/modra-framework/modra/observability"
	"github.com/modra-framework/modra/queue"
)

// Option configures an Outbox.
type Option func(*Outbox)

// WithTelemetry attaches telemetry used for trace context propagation.
func WithTelemetry(telemetry *observability.Telemetry) Option {
	return func(o *Outbox) {
		if telemetry != nil {
			o.telemetry = telemetry
		}
	}
}

// WithInterval sets the Relay run polling interval.
func WithInterval(interval time.Duration) Option {
	return func(o *Outbox) {
		if interval > 0 {
			o.interval = interval
		}
	}
}

// Outbox writes jobs in the caller's transaction and relays them to a Queue.
type Outbox struct {
	db        *database.DB
	queue     *queue.Queue
	telemetry *observability.Telemetry
	interval  time.Duration
}

// New creates an Outbox backed by db and publishing to q.
func New(db *database.DB, q *queue.Queue, opts ...Option) *Outbox {
	o := &Outbox{db: db, queue: q, interval: time.Second}
	for _, opt := range opts {
		if opt != nil {
			opt(o)
		}
	}
	return o
}

// EnqueueTx inserts an outbox row inside tx. The job becomes visible to Relay
// only after tx commits.
func (o *Outbox) EnqueueTx(ctx context.Context, tx *database.Tx, name string, payload []byte, opts ...queue.EnqueueOption) error {
	if o == nil || o.db == nil {
		return errors.New("queue/outbox: nil database")
	}
	if tx == nil {
		return errors.New("queue/outbox: EnqueueTx requires a transaction")
	}
	if name == "" {
		return queue.ErrInvalidJob
	}
	eopts := queue.NewEnqueueOptions(opts...)
	headers := make(map[string]string, len(eopts.Headers)+2)
	maps.Copy(headers, eopts.Headers)
	if o.telemetry != nil {
		maps.Copy(headers, o.telemetry.Inject(ctx))
	}
	headerBytes, err := json.Marshal(headers)
	if err != nil {
		return fmt.Errorf("queue/outbox: encode headers: %w", err)
	}
	now := time.Now()
	id := newID()
	var idem any
	if eopts.IdempotencyKey != "" {
		idem = eopts.IdempotencyKey
	}
	const insertSQL = `
INSERT INTO modra_outbox
  (id, name, queue, payload, headers, idempotency_key, max_attempts, timeout_ms, available_at, created_at)
VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7, $8, $9, $10)`
	payloadCopy := append([]byte{}, payload...)
	if _, err := tx.Exec(ctx, insertSQL,
		id, name, eopts.Queue, payloadCopy, string(headerBytes), idem,
		eopts.MaxAttempts, eopts.Timeout.Milliseconds(), now.Add(eopts.Delay), now,
	); err != nil {
		return fmt.Errorf("queue/outbox: enqueue tx: %w", err)
	}
	return nil
}

type outboxRow struct {
	ID             string
	Name           string
	Queue          string
	Payload        []byte
	Headers        map[string]string
	IdempotencyKey string
	MaxAttempts    int
	TimeoutMS      int64
	AvailableAt    time.Time
}

// RelayOnce claims up to limit unpublished outbox rows with SKIP LOCKED and
// publishes them to the Queue. Failed rows remain unpublished for the next run.
func (o *Outbox) RelayOnce(ctx context.Context, limit int) (int, error) {
	if o == nil || o.db == nil || o.queue == nil {
		return 0, errors.New("queue/outbox: nil database or queue")
	}
	if limit <= 0 {
		limit = 100
	}
	tx, err := o.db.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("queue/outbox: begin relay: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
SELECT id, name, queue, payload, headers, COALESCE(idempotency_key, ''), max_attempts, timeout_ms, available_at
FROM modra_outbox
WHERE published_at IS NULL
ORDER BY created_at, id
FOR UPDATE SKIP LOCKED
LIMIT $1`, limit)
	if err != nil {
		return 0, fmt.Errorf("queue/outbox: select pending: %w", err)
	}
	var pending []outboxRow
	for rows.Next() {
		var (
			row         outboxRow
			headerBytes []byte
		)
		if err := rows.Scan(&row.ID, &row.Name, &row.Queue, &row.Payload, &headerBytes,
			&row.IdempotencyKey, &row.MaxAttempts, &row.TimeoutMS, &row.AvailableAt); err != nil {
			rows.Close()
			return 0, fmt.Errorf("queue/outbox: scan pending: %w", err)
		}
		row.Headers = map[string]string{}
		if len(headerBytes) > 0 {
			_ = json.Unmarshal(headerBytes, &row.Headers)
		}
		pending = append(pending, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, fmt.Errorf("queue/outbox: iterate pending: %w", err)
	}
	rows.Close()

	published := 0
	var errs []error
	for _, row := range pending {
		enqueueCtx := ctx
		if o.telemetry != nil {
			enqueueCtx = o.telemetry.Extract(enqueueCtx, row.Headers)
		}
		delay := time.Until(row.AvailableAt)
		if delay < 0 {
			delay = 0
		}
		opts := []queue.EnqueueOption{
			queue.WithQueue(row.Queue),
			queue.WithDelay(delay),
			queue.WithMaxAttempts(row.MaxAttempts),
			queue.WithTimeout(time.Duration(row.TimeoutMS) * time.Millisecond),
			queue.WithHeaders(row.Headers),
		}
		if row.IdempotencyKey != "" {
			opts = append(opts, queue.WithIdempotencyKey(row.IdempotencyKey))
		}
		if _, err := o.queue.Enqueue(enqueueCtx, row.Name, row.Payload, opts...); err != nil {
			if _, updateErr := tx.Exec(ctx,
				`UPDATE modra_outbox SET attempts = attempts + 1, last_error = $2 WHERE id = $1`,
				row.ID, err.Error()); updateErr != nil {
				errs = append(errs, updateErr)
			}
			errs = append(errs, fmt.Errorf("queue/outbox: publish %s: %w", row.ID, err))
			continue
		}
		if _, err := tx.Exec(ctx,
			`UPDATE modra_outbox SET published_at = now(), attempts = attempts + 1, last_error = NULL WHERE id = $1`,
			row.ID); err != nil {
			errs = append(errs, fmt.Errorf("queue/outbox: mark published %s: %w", row.ID, err))
			continue
		}
		published++
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("queue/outbox: commit relay: %w", err)
	}
	return published, errors.Join(errs...)
}

// Run repeatedly calls RelayOnce until ctx is canceled. It returns nil after a
// graceful context cancel.
func (o *Outbox) Run(ctx context.Context) error {
	if o == nil {
		return errors.New("queue/outbox: nil outbox")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		if _, err := o.RelayOnce(ctx, 100); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		timer := time.NewTimer(o.interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
}

// Cleanup deletes published outbox rows older than before.
func (o *Outbox) Cleanup(ctx context.Context, before time.Time) (int64, error) {
	if o == nil || o.db == nil {
		return 0, errors.New("queue/outbox: nil database")
	}
	tag, err := o.db.Exec(ctx,
		`DELETE FROM modra_outbox WHERE published_at IS NOT NULL AND published_at < $1`, before)
	if err != nil {
		return 0, fmt.Errorf("queue/outbox: cleanup: %w", err)
	}
	return tag.RowsAffected(), nil
}

// Migrations returns the outbox table migration. Register it in a module's
// migration source alongside queue/postgres.Migrations().
func Migrations() []migration.Migration {
	return []migration.Migration{
		{
			Name: "001_create_modra_outbox",
			Up: `
CREATE TABLE modra_outbox (
    id text PRIMARY KEY,
    name text NOT NULL,
    queue text NOT NULL DEFAULT 'default',
    payload bytea NOT NULL,
    headers jsonb NOT NULL DEFAULT '{}'::jsonb,
    idempotency_key text,
    max_attempts integer NOT NULL,
    timeout_ms bigint NOT NULL,
    available_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz,
    attempts integer NOT NULL DEFAULT 0,
    last_error text
);
CREATE INDEX modra_outbox_pending_idx ON modra_outbox (created_at, id) WHERE published_at IS NULL;`,
			Down: `DROP TABLE modra_outbox`,
		},
	}
}

func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("%d", time.Now().UnixNano())
}
