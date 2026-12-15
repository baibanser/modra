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

	"github.com/baibanser/modra/database"
	"github.com/baibanser/modra/database/migration"
	"github.com/baibanser/modra/observability"
	"github.com/baibanser/modra/queue"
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
	Attempts       int
}

const (
	maxRelayAttempts = 5
	cleanupBatchSize = 1000
)

// RelayOnce claims up to limit unpublished outbox rows with SKIP LOCKED and
// publishes them to the Queue. Failed rows remain unpublished for the next run.
func (o *Outbox) RelayOnce(ctx context.Context, limit int) (int, error) {
	if o == nil || o.db == nil || o.queue == nil {
		return 0, errors.New("queue/outbox: nil database or queue")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if limit <= 0 {
		limit = 100
	}
	pending, err := o.claim(ctx, limit)
	if err != nil {
		return 0, err
	}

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
		idemKey := row.IdempotencyKey
		if idemKey == "" {
			idemKey = row.ID
		}
		opts := []queue.EnqueueOption{
			queue.WithQueue(row.Queue),
			queue.WithDelay(delay),
			queue.WithMaxAttempts(row.MaxAttempts),
			queue.WithTimeout(time.Duration(row.TimeoutMS) * time.Millisecond),
			queue.WithHeaders(row.Headers),
			queue.WithIdempotencyKey(idemKey),
		}
		if _, err := o.queue.Enqueue(enqueueCtx, row.Name, row.Payload, opts...); err != nil {
			if updateErr := o.markFailed(ctx, row, err); updateErr != nil {
				errs = append(errs, updateErr)
			}
			errs = append(errs, fmt.Errorf("queue/outbox: publish %s: %w", row.ID, err))
			continue
		}
		if err := o.markPublished(ctx, row.ID); err != nil {
			errs = append(errs, err)
			continue
		}
		published++
	}
	return published, errors.Join(errs...)
}

func (o *Outbox) claim(ctx context.Context, limit int) ([]outboxRow, error) {
	tx, err := o.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("queue/outbox: begin claim: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
WITH claimed AS (
  SELECT id FROM modra_outbox
  WHERE published_at IS NULL
    AND attempts < $2
    AND (next_attempt_at IS NULL OR next_attempt_at <= now())
    AND (claimed_until IS NULL OR claimed_until <= now())
  ORDER BY created_at, id
  FOR UPDATE SKIP LOCKED
  LIMIT $1
)
UPDATE modra_outbox o
SET claimed_until = now() + interval '60 seconds'
FROM claimed c
WHERE o.id = c.id
RETURNING o.id, o.name, o.queue, o.payload, o.headers, COALESCE(o.idempotency_key, ''),
          o.max_attempts, o.timeout_ms, o.available_at, o.attempts`, limit, maxRelayAttempts)
	if err != nil {
		return nil, fmt.Errorf("queue/outbox: claim pending: %w", err)
	}
	var pending []outboxRow
	for rows.Next() {
		var (
			row         outboxRow
			headerBytes []byte
		)
		if err := rows.Scan(&row.ID, &row.Name, &row.Queue, &row.Payload, &headerBytes,
			&row.IdempotencyKey, &row.MaxAttempts, &row.TimeoutMS, &row.AvailableAt, &row.Attempts); err != nil {
			rows.Close()
			return nil, fmt.Errorf("queue/outbox: scan claimed row: %w", err)
		}
		row.Headers = map[string]string{}
		if len(headerBytes) > 0 {
			if err := json.Unmarshal(headerBytes, &row.Headers); err != nil {
				rows.Close()
				return nil, fmt.Errorf("queue/outbox: decode headers for %s: %w", row.ID, err)
			}
		}
		pending = append(pending, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("queue/outbox: iterate claimed rows: %w", err)
	}
	rows.Close()
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("queue/outbox: commit claim: %w", err)
	}
	return pending, nil
}

func (o *Outbox) markPublished(ctx context.Context, id string) error {
	tag, err := o.db.Exec(ctx,
		`UPDATE modra_outbox
		 SET published_at = now(), attempts = attempts + 1, last_error = NULL, claimed_until = NULL
		 WHERE id = $1 AND published_at IS NULL`, id)
	if err != nil {
		return fmt.Errorf("queue/outbox: mark published %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("queue/outbox: mark published %s: row missing or already published", id)
	}
	return nil
}

func (o *Outbox) markFailed(ctx context.Context, row outboxRow, publishErr error) error {
	delay := relayRetryDelay(row.Attempts)
	tag, err := o.db.Exec(ctx,
		`UPDATE modra_outbox
		 SET attempts = attempts + 1, last_error = $2, claimed_until = NULL,
		     next_attempt_at = now() + ($3::bigint * interval '1 second')
		 WHERE id = $1 AND published_at IS NULL`,
		row.ID, publishErr.Error(), int64(delay.Seconds()))
	if err != nil {
		return fmt.Errorf("queue/outbox: mark failed %s: %w", row.ID, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("queue/outbox: mark failed %s: row missing or already published", row.ID)
	}
	return nil
}

func relayRetryDelay(attempts int) time.Duration {
	if attempts < 0 {
		attempts = 0
	}
	delay := time.Second
	for i := 0; i < attempts; i++ {
		delay *= 2
		if delay >= 5*time.Minute {
			return 5 * time.Minute
		}
	}
	return delay
}

// Run repeatedly calls RelayOnce until ctx is canceled. Per-batch publish errors
// are retried on the next interval; it returns nil after a graceful context
// cancel.
func (o *Outbox) Run(ctx context.Context) error {
	if o == nil {
		return errors.New("queue/outbox: nil outbox")
	}
	if o.db == nil || o.queue == nil {
		return errors.New("queue/outbox: nil database or queue")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		_, _ = o.RelayOnce(ctx, 100)
		if ctx.Err() != nil {
			return nil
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

// Cleanup deletes published outbox rows older than before in bounded batches.
func (o *Outbox) Cleanup(ctx context.Context, before time.Time) (int64, error) {
	if o == nil || o.db == nil {
		return 0, errors.New("queue/outbox: nil database")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var total int64
	for {
		tag, err := o.db.Exec(ctx, `
WITH doomed AS (
  SELECT id FROM modra_outbox
  WHERE published_at IS NOT NULL AND published_at < $1
  LIMIT $2
)
DELETE FROM modra_outbox o
USING doomed d
WHERE o.id = d.id`, before, cleanupBatchSize)
		if err != nil {
			return total, fmt.Errorf("queue/outbox: cleanup: %w", err)
		}
		deleted := tag.RowsAffected()
		total += deleted
		if deleted < cleanupBatchSize {
			return total, nil
		}
		if err := ctx.Err(); err != nil {
			return total, err
		}
	}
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
		{
			Name: "002_add_outbox_relay_state",
			Up: `
ALTER TABLE modra_outbox ADD COLUMN IF NOT EXISTS claimed_until timestamptz;
ALTER TABLE modra_outbox ADD COLUMN IF NOT EXISTS next_attempt_at timestamptz;
CREATE INDEX IF NOT EXISTS modra_outbox_published_idx ON modra_outbox (published_at);
CREATE INDEX IF NOT EXISTS modra_outbox_claim_idx ON modra_outbox (next_attempt_at, created_at, id) WHERE published_at IS NULL;`,
			Down: `DROP INDEX IF EXISTS modra_outbox_claim_idx;
DROP INDEX IF EXISTS modra_outbox_published_idx;
ALTER TABLE modra_outbox DROP COLUMN IF EXISTS next_attempt_at;
ALTER TABLE modra_outbox DROP COLUMN IF EXISTS claimed_until;`,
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
