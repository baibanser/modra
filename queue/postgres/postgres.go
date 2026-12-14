// Package postgres implements a PostgreSQL-backed queue driver.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/modra-framework/modra/database"
	"github.com/modra-framework/modra/database/migration"
	"github.com/modra-framework/modra/queue"
)

// Driver stores queue jobs in PostgreSQL.
type Driver struct {
	db *database.DB
}

// New creates a PostgreSQL queue driver over db.
func New(db *database.DB) *Driver {
	return &Driver{db: db}
}

var _ queue.Driver = (*Driver)(nil)

// Enqueue inserts a job. An idempotency key conflict returns the existing ID.
func (d *Driver) Enqueue(ctx context.Context, job *queue.Job) (string, error) {
	if d == nil || d.db == nil {
		return "", errors.New("queue/postgres: nil database")
	}
	if job == nil || job.Name == "" {
		return "", queue.ErrInvalidJob
	}
	headers := job.Headers
	if headers == nil {
		headers = map[string]string{}
	}
	headerBytes, err := json.Marshal(headers)
	if err != nil {
		return "", fmt.Errorf("queue/postgres: encode headers: %w", err)
	}
	now := time.Now()
	availableAt := job.AvailableAt
	if availableAt.IsZero() {
		availableAt = now
	}
	createdAt := job.CreatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	queueName := job.Queue
	if queueName == "" {
		queueName = queue.DefaultQueue
	}
	maxAttempts := job.MaxAttempts
	if maxAttempts < 1 {
		maxAttempts = queue.DefaultMaxAttempts
	}
	timeout := job.Timeout
	if timeout <= 0 {
		timeout = queue.DefaultTimeout
	}
	var idem any
	if job.IdempotencyKey != "" {
		idem = job.IdempotencyKey
	}
	const insertSQL = `
INSERT INTO modra_jobs
  (id, name, queue, payload, headers, attempts, max_attempts, timeout_ms, available_at, status, idempotency_key, created_at)
VALUES ($1, $2, $3, $4, $5::jsonb, 0, $6, $7, $8, 'pending', $9, $10)
ON CONFLICT (idempotency_key) DO NOTHING
RETURNING id`
	payload := job.Payload
	if payload == nil {
		payload = []byte{}
	}
	var storedID string
	err = d.db.QueryRow(ctx, insertSQL,
		job.ID, job.Name, queueName, payload, string(headerBytes), maxAttempts,
		timeout.Milliseconds(), availableAt, idem, createdAt,
	).Scan(&storedID)
	if err == nil {
		return storedID, nil
	}
	if !errors.Is(err, database.ErrNoRows) {
		return "", fmt.Errorf("queue/postgres: enqueue: %w", err)
	}
	if job.IdempotencyKey == "" {
		return "", fmt.Errorf("queue/postgres: enqueue returned no row")
	}
	// The partial unique index conflict means a job with these fields already exists.
	if err := d.db.QueryRow(ctx, `SELECT id FROM modra_jobs WHERE idempotency_key = $1`, job.IdempotencyKey).Scan(&storedID); err != nil {
		return "", fmt.Errorf("queue/postgres: resolve idempotency key: %w", err)
	}
	return storedID, nil
}

// Reserve claims one due job using FOR UPDATE SKIP LOCKED and extends its lease.
func (d *Driver) Reserve(ctx context.Context, queues []string, lease time.Duration, workerID string) (*queue.Job, error) {
	if d == nil || d.db == nil {
		return nil, errors.New("queue/postgres: nil database")
	}
	if len(queues) == 0 {
		queues = []string{queue.DefaultQueue}
	}
	if lease <= 0 {
		lease = queue.DefaultLease
	}
	lockedUntil := time.Now().Add(lease)
	const reserveSQL = `
UPDATE modra_jobs
SET status = 'reserved', locked_until = $2, attempts = attempts + 1
WHERE id = (
  SELECT id FROM modra_jobs
  WHERE queue = ANY($1)
    AND (
      (status = 'pending' AND available_at <= now())
      OR (status = 'reserved' AND locked_until IS NOT NULL AND locked_until <= now())
    )
  ORDER BY available_at, created_at
  FOR UPDATE SKIP LOCKED
  LIMIT 1
)
RETURNING id, name, queue, payload, headers, attempts, max_attempts, timeout_ms,
          available_at, created_at, COALESCE(last_error, ''), COALESCE(idempotency_key, '')`

	row := d.db.QueryRow(ctx, reserveSQL, queues, lockedUntil)
	job, err := scanJob(row)
	if err != nil {
		if errors.Is(err, database.ErrNoRows) {
			return nil, queue.ErrNoJob
		}
		return nil, fmt.Errorf("queue/postgres: reserve: %w", err)
	}
	return job, nil
}

// Ack marks a reserved job as done.
func (d *Driver) Ack(ctx context.Context, job *queue.Job) error {
	if d == nil || d.db == nil || job == nil {
		return nil
	}
	_, err := d.db.Exec(ctx,
		`UPDATE modra_jobs SET status = 'done', finished_at = now(), locked_until = NULL WHERE id = $1 AND status = 'reserved'`,
		job.ID)
	return err
}

// Retry schedules a reserved job for another attempt.
func (d *Driver) Retry(ctx context.Context, job *queue.Job, availableAt time.Time, lastError string) error {
	if d == nil || d.db == nil || job == nil {
		return nil
	}
	_, err := d.db.Exec(ctx,
		`UPDATE modra_jobs SET status = 'pending', available_at = $2, locked_until = NULL, last_error = $3 WHERE id = $1 AND status = 'reserved'`,
		job.ID, availableAt, lastError)
	return err
}

// DeadLetter marks a reserved job as permanently failed.
func (d *Driver) DeadLetter(ctx context.Context, job *queue.Job, lastError string) error {
	if d == nil || d.db == nil || job == nil {
		return nil
	}
	_, err := d.db.Exec(ctx,
		`UPDATE modra_jobs SET status = 'dead', locked_until = NULL, last_error = $2, finished_at = now() WHERE id = $1 AND status = 'reserved'`,
		job.ID, lastError)
	return err
}

// Release returns a reserved job to pending without consuming an attempt.
func (d *Driver) Release(ctx context.Context, job *queue.Job) error {
	if d == nil || d.db == nil || job == nil {
		return nil
	}
	_, err := d.db.Exec(ctx,
		`UPDATE modra_jobs SET status = 'pending', locked_until = NULL, attempts = GREATEST(attempts - 1, 0), available_at = now() WHERE id = $1 AND status = 'reserved'`,
		job.ID)
	return err
}

// DeadLetters returns dead-lettered jobs, newest first.
func (d *Driver) DeadLetters(ctx context.Context, queueName string, limit int) ([]queue.Job, error) {
	if d == nil || d.db == nil {
		return nil, errors.New("queue/postgres: nil database")
	}
	if limit <= 0 {
		limit = 100
	}
	sql := `SELECT id, name, queue, payload, headers, attempts, max_attempts, timeout_ms,
          available_at, created_at, COALESCE(last_error, ''), COALESCE(idempotency_key, '')
          FROM modra_jobs WHERE status = 'dead'`
	args := []any{}
	if queueName != "" {
		sql += ` AND queue = $1`
		args = append(args, queueName)
	}
	sql += ` ORDER BY created_at DESC LIMIT ` + fmt.Sprintf("%d", limit)
	rows, err := d.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("queue/postgres: dead letters: %w", err)
	}
	defer rows.Close()
	out := make([]queue.Job, 0)
	for rows.Next() {
		job, err := scanJob(rows)
		if err != nil {
			return nil, fmt.Errorf("queue/postgres: scan dead letter: %w", err)
		}
		out = append(out, *job)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("queue/postgres: iterate dead letters: %w", err)
	}
	return out, nil
}

// Migrations returns the queue table migrations. Register them in a module's
// migration source.
func Migrations() []migration.Migration {
	return []migration.Migration{
		{
			Name: "001_create_modra_jobs",
			Up: `
CREATE TABLE modra_jobs (
    id text PRIMARY KEY,
    name text NOT NULL,
    queue text NOT NULL DEFAULT 'default',
    payload bytea NOT NULL,
    headers jsonb NOT NULL DEFAULT '{}'::jsonb,
    attempts integer NOT NULL DEFAULT 0,
    max_attempts integer NOT NULL,
    timeout_ms bigint NOT NULL,
    available_at timestamptz NOT NULL DEFAULT now(),
    locked_until timestamptz,
    status text NOT NULL DEFAULT 'pending',
    idempotency_key text,
    last_error text,
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz
);
CREATE INDEX modra_jobs_pending_idx ON modra_jobs (status, queue, available_at);
CREATE UNIQUE INDEX modra_jobs_idempotency_idx ON modra_jobs (idempotency_key);`,
			Down: `DROP TABLE modra_jobs`,
		},
	}
}

type scanner interface {
	Scan(dest ...any) error
}

func scanJob(row scanner) (*queue.Job, error) {
	var (
		job         queue.Job
		headers     []byte
		maxAttempts int
		timeoutMS   int64
	)
	if err := row.Scan(
		&job.ID, &job.Name, &job.Queue, &job.Payload, &headers,
		&job.Attempts, &maxAttempts, &timeoutMS,
		&job.AvailableAt, &job.CreatedAt, &job.LastError, &job.IdempotencyKey,
	); err != nil {
		return nil, err
	}
	job.MaxAttempts = maxAttempts
	job.Timeout = time.Duration(timeoutMS) * time.Millisecond
	job.Headers = map[string]string{}
	if len(headers) > 0 {
		_ = json.Unmarshal(headers, &job.Headers)
	}
	return &job, nil
}
