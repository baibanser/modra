// Package postgres implements a PostgreSQL-backed queue driver.
package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/baibanser/modra/database"
	"github.com/baibanser/modra/database/migration"
	"github.com/baibanser/modra/queue"
)

// Driver stores queue jobs in PostgreSQL.
type Driver struct {
	db *database.DB

	mu         sync.Mutex
	leaseByJob map[*queue.Job]string
	leaseByID  map[string]*queue.Job
}

// New creates a PostgreSQL queue driver over db.
func New(db *database.DB) *Driver {
	return &Driver{
		db:         db,
		leaseByJob: make(map[*queue.Job]string),
		leaseByID:  make(map[string]*queue.Job),
	}
}

func (d *Driver) recordLease(job *queue.Job, token string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.leaseByJob == nil {
		d.leaseByJob = make(map[*queue.Job]string)
	}
	if d.leaseByID == nil {
		d.leaseByID = make(map[string]*queue.Job)
	}
	if old := d.leaseByID[job.ID]; old != nil && old != job {
		delete(d.leaseByJob, old)
	}
	d.leaseByJob[job] = token
	d.leaseByID[job.ID] = job
}

func (d *Driver) leaseToken(job *queue.Job) (string, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	token, ok := d.leaseByJob[job]
	return token, ok
}

func (d *Driver) clearLease(job *queue.Job) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.leaseByJob, job)
	if d.leaseByID[job.ID] == job {
		delete(d.leaseByID, job.ID)
	}
}

func newLeaseToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("%d", time.Now().UnixNano())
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
	leaseMS := lease.Milliseconds()
	if leaseMS < 1 {
		leaseMS = 1
	}
	token := newLeaseToken()
	const reserveSQL = `
UPDATE modra_jobs
SET status = 'reserved',
    locked_until = now() + (GREATEST($2::bigint, timeout_ms + 30000) * interval '1 millisecond'),
    attempts = attempts + 1,
    worker_id = $3,
    lease_token = $4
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

	row := d.db.QueryRow(ctx, reserveSQL, queues, leaseMS, workerID, token)
	job, err := scanJob(row)
	if err != nil {
		if errors.Is(err, database.ErrNoRows) {
			return nil, queue.ErrNoJob
		}
		return nil, fmt.Errorf("queue/postgres: reserve: %w", err)
	}
	d.recordLease(job, token)
	return job, nil
}

func (d *Driver) updateLeased(ctx context.Context, job *queue.Job, sql string, args ...any) error {
	if d == nil || d.db == nil || job == nil {
		return nil
	}
	token, ok := d.leaseToken(job)
	if !ok {
		return fmt.Errorf("queue/postgres: lease lost for job %s", job.ID)
	}
	allArgs := append([]any{job.ID, token}, args...)
	tag, err := d.db.Exec(ctx, sql, allArgs...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		d.clearLease(job)
		return fmt.Errorf("queue/postgres: lease lost for job %s", job.ID)
	}
	d.clearLease(job)
	return nil
}

// Ack marks a reserved job as done.
func (d *Driver) Ack(ctx context.Context, job *queue.Job) error {
	return d.updateLeased(ctx, job,
		`UPDATE modra_jobs SET status = 'done', finished_at = now(), locked_until = NULL, worker_id = NULL, lease_token = NULL
		 WHERE id = $1 AND status = 'reserved' AND lease_token = $2`)
}

// Retry schedules a reserved job for another attempt.
func (d *Driver) Retry(ctx context.Context, job *queue.Job, availableAt time.Time, lastError string) error {
	return d.updateLeased(ctx, job,
		`UPDATE modra_jobs SET status = 'pending', available_at = $3, locked_until = NULL, last_error = $4, worker_id = NULL, lease_token = NULL
		 WHERE id = $1 AND status = 'reserved' AND lease_token = $2`,
		availableAt, lastError)
}

// DeadLetter marks a reserved job as permanently failed.
func (d *Driver) DeadLetter(ctx context.Context, job *queue.Job, lastError string) error {
	return d.updateLeased(ctx, job,
		`UPDATE modra_jobs SET status = 'dead', locked_until = NULL, last_error = $3, finished_at = now(), worker_id = NULL, lease_token = NULL
		 WHERE id = $1 AND status = 'reserved' AND lease_token = $2`,
		lastError)
}

// Release returns a reserved job to pending without consuming an attempt.
func (d *Driver) Release(ctx context.Context, job *queue.Job) error {
	return d.updateLeased(ctx, job,
		`UPDATE modra_jobs SET status = 'pending', locked_until = NULL, attempts = GREATEST(attempts - 1, 0),
		 available_at = now(), worker_id = NULL, lease_token = NULL
		 WHERE id = $1 AND status = 'reserved' AND lease_token = $2`)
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
		{
			Name: "002_add_job_lease_fencing",
			Up: `
ALTER TABLE modra_jobs ADD COLUMN IF NOT EXISTS worker_id text;
ALTER TABLE modra_jobs ADD COLUMN IF NOT EXISTS lease_token text;
CREATE INDEX IF NOT EXISTS modra_jobs_lease_idx ON modra_jobs (status, locked_until);`,
			Down: `DROP INDEX IF EXISTS modra_jobs_lease_idx;
ALTER TABLE modra_jobs DROP COLUMN IF EXISTS lease_token;
ALTER TABLE modra_jobs DROP COLUMN IF EXISTS worker_id;`,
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
		if err := json.Unmarshal(headers, &job.Headers); err != nil {
			return nil, fmt.Errorf("queue/postgres: decode headers: %w", err)
		}
	}
	return &job, nil
}
