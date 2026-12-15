package database

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DB is a PostgreSQL connection pool wrapper.
type DB struct {
	pool      *pgxpool.Pool
	closeOnce sync.Once
}

// Close closes the pool. It is idempotent.
func (db *DB) Close() {
	if db == nil || db.pool == nil {
		return
	}
	db.closeOnce.Do(func() { db.pool.Close() })
}

// Ping verifies connectivity.
func (db *DB) Ping(ctx context.Context) error {
	return db.pool.Ping(ctx)
}

// Pgx returns the underlying pgx pool as an escape hatch.
func (db *DB) Pgx() *pgxpool.Pool {
	return db.pool
}

func (db *DB) pingRetry(ctx context.Context, attempts int, backoff, timeout time.Duration) error {
	if attempts < 1 {
		attempts = 1
	}
	if backoff <= 0 {
		backoff = 100 * time.Millisecond
	}

	var last error
	for i := 0; i < attempts; i++ {
		pingCtx := ctx
		var cancel context.CancelFunc
		if timeout > 0 {
			pingCtx, cancel = context.WithTimeout(ctx, timeout)
		}
		err := db.pool.Ping(pingCtx)
		if cancel != nil {
			cancel()
		}
		if err == nil {
			return nil
		}
		last = err

		if i == attempts-1 {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
	}
	return fmt.Errorf("database: connect after %d attempt(s): %w", attempts, last)
}

// Query executes SQL and returns rows.
func (db *DB) Query(ctx context.Context, sql string, args ...any) (Rows, error) {
	rows, err := db.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return newRows(rows), nil
}

// QueryRow executes SQL returning one row.
func (db *DB) QueryRow(ctx context.Context, sql string, args ...any) Row {
	return db.pool.QueryRow(ctx, sql, args...)
}

// Exec executes SQL.
func (db *DB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return db.pool.Exec(ctx, sql, args...)
}

// Begin starts a transaction.
func (db *DB) Begin(ctx context.Context) (*Tx, error) {
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &Tx{tx: tx}, nil
}

// Transaction runs fn in a transaction. Returning an error rolls back.
func (db *DB) Transaction(ctx context.Context, fn func(*Tx) error) error {
	if fn == nil {
		return errors.New("database: nil transaction function")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}

	var fnErr error
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				_ = rollbackWithTimeout(ctx, tx)
				panic(recovered)
			}
		}()
		fnErr = fn(tx)
	}()
	if fnErr != nil {
		if rbErr := rollbackWithTimeout(ctx, tx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			return errors.Join(fnErr, rbErr)
		}
		return fnErr
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return nil
}

func rollbackWithTimeout(ctx context.Context, tx *Tx) error {
	rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return tx.Rollback(rollbackCtx)
}

// Table starts a Query Builder query against a table.
func (db *DB) Table(name string) *Query {
	return newQuery(db, name)
}
