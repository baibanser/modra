package database

import (
	"context"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type txState int

const (
	txActive txState = iota
	txCommitted
	txRolledBack
	txFailed
)

// Tx is a transaction wrapper.
type Tx struct {
	tx    pgx.Tx
	mu    sync.Mutex
	state txState
	err   error
}

// Query executes SQL inside the transaction.
func (tx *Tx) Query(ctx context.Context, sql string, args ...any) (Rows, error) {
	rows, err := tx.tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return newRows(rows), nil
}

// QueryRow executes SQL returning one row inside the transaction.
func (tx *Tx) QueryRow(ctx context.Context, sql string, args ...any) Row {
	return tx.tx.QueryRow(ctx, sql, args...)
}

// Exec executes SQL inside the transaction.
func (tx *Tx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return tx.tx.Exec(ctx, sql, args...)
}

// Table starts a Query Builder query bound to the transaction.
func (tx *Tx) Table(name string) *Query {
	return newQuery(tx, name)
}

// Commit commits the transaction. Committing an already finished transaction
// returns pgx.ErrTxClosed; a failed Commit is never reported as success.
func (tx *Tx) Commit(ctx context.Context) error {
	tx.mu.Lock()
	defer tx.mu.Unlock()

	switch tx.state {
	case txCommitted, txRolledBack:
		return pgx.ErrTxClosed
	case txFailed:
		if tx.err != nil {
			return tx.err
		}
		return pgx.ErrTxClosed
	}
	if err := tx.tx.Commit(ctx); err != nil {
		tx.state = txFailed
		tx.err = err
		return err
	}
	tx.state = txCommitted
	return nil
}

// Rollback rolls back the transaction. It is a no-op after a successful
// Commit; rolling back an already closed or failed transaction returns an
// error.
func (tx *Tx) Rollback(ctx context.Context) error {
	tx.mu.Lock()
	defer tx.mu.Unlock()

	switch tx.state {
	case txCommitted:
		return nil
	case txRolledBack:
		return pgx.ErrTxClosed
	case txFailed:
		if tx.err != nil {
			return tx.err
		}
		return pgx.ErrTxClosed
	}
	if err := tx.tx.Rollback(ctx); err != nil {
		tx.state = txFailed
		tx.err = err
		return err
	}
	tx.state = txRolledBack
	return nil
}

func (tx *Tx) active() bool {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	return tx.state == txActive
}
