package database

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Tx is a transaction wrapper.
type Tx struct {
	tx   pgx.Tx
	done bool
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

// Commit commits the transaction. Calling it twice is a no-op.
func (tx *Tx) Commit(ctx context.Context) error {
	if tx.done {
		return nil
	}
	tx.done = true
	return tx.tx.Commit(ctx)
}

// Rollback rolls back the transaction. It is a no-op after Commit.
func (tx *Tx) Rollback(ctx context.Context) error {
	if tx.done {
		return nil
	}
	tx.done = true
	return tx.tx.Rollback(ctx)
}
