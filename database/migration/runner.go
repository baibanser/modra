package migration

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/modra-framework/modra/database"
)

const (
	defaultTable    = "modra_migrations"
	advisoryLockKey = int64(0x4D4F4452414D4947)
)

type appliedMigration struct {
	Module    string
	Name      string
	Checksum  string
	Batch     int
	AppliedAt time.Time
}

func (a appliedMigration) key() string { return a.Module + "/" + a.Name }

// Runner applies SQL migrations with an advisory lock and a version table.
type Runner struct {
	DB    *database.DB
	Table string
}

// NewRunner creates a migration runner.
func NewRunner(db *database.DB) *Runner {
	return &Runner{DB: db, Table: defaultTable}
}

func (r *Runner) table() string {
	name := r.Table
	if name == "" {
		name = defaultTable
	}
	return pgx.Identifier{name}.Sanitize()
}

// Up applies all pending migrations in source order.
func (r *Runner) Up(ctx context.Context, sources ...Source) error {
	if r.DB == nil {
		return errors.New("migration: nil database")
	}

	conn, err := r.DB.Pgx().Acquire(ctx)
	if err != nil {
		return fmt.Errorf("migration: acquire connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", advisoryLockKey); err != nil {
		return fmt.Errorf("migration: acquire lock: %w", err)
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = conn.Exec(unlockCtx, "SELECT pg_advisory_unlock($1)", advisoryLockKey)
	}()

	if err := r.ensureTable(ctx, conn); err != nil {
		return err
	}
	applied, maxBatch, err := r.loadApplied(ctx, conn)
	if err != nil {
		return err
	}

	batch := maxBatch + 1
	for _, source := range sources {
		if source.Module == "" {
			return errors.New("migration: empty module name")
		}
		for _, m := range source.Migrations {
			if m.Name == "" {
				return fmt.Errorf("migration: %s has empty migration name", source.Module)
			}
			if m.Up == "" {
				return fmt.Errorf("migration: %s/%s has empty Up SQL", source.Module, m.Name)
			}
			key := source.Module + "/" + m.Name
			sum := checksum(m.Up)
			if existing, ok := applied[key]; ok {
				if existing.Checksum != sum {
					return fmt.Errorf("migration: %s checksum changed", key)
				}
				continue
			}
			if err := r.apply(ctx, conn, source.Module, m, sum, batch); err != nil {
				return err
			}
		}
	}
	return nil
}

// Status returns the applied/pending state for the given sources.
func (r *Runner) Status(ctx context.Context, sources ...Source) ([]Status, error) {
	if r.DB == nil {
		return nil, errors.New("migration: nil database")
	}
	conn, err := r.DB.Pgx().Acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Release()

	if err := r.ensureTable(ctx, conn); err != nil {
		return nil, err
	}
	applied, _, err := r.loadApplied(ctx, conn)
	if err != nil {
		return nil, err
	}

	var out []Status
	for _, source := range sources {
		for _, m := range source.Migrations {
			key := source.Module + "/" + m.Name
			st := Status{
				Module:   source.Module,
				Name:     m.Name,
				Checksum: checksum(m.Up),
			}
			if a, ok := applied[key]; ok {
				st.Applied = true
				st.AppliedChecksum = a.Checksum
				st.Batch = a.Batch
				st.AppliedAt = a.AppliedAt
			}
			out = append(out, st)
		}
	}
	return out, nil
}

func (r *Runner) ensureTable(ctx context.Context, conn *pgxpool.Conn) error {
	sql := fmt.Sprintf(`
CREATE TABLE IF NOT EXISTS %s (
    module text NOT NULL,
    name text NOT NULL,
    checksum text NOT NULL,
    batch integer NOT NULL,
    applied_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (module, name)
)`, r.table())
	if _, err := conn.Exec(ctx, sql); err != nil {
		return fmt.Errorf("migration: create version table: %w", err)
	}
	return nil
}

func (r *Runner) loadApplied(ctx context.Context, conn *pgxpool.Conn) (map[string]appliedMigration, int, error) {
	rows, err := conn.Query(ctx, fmt.Sprintf(
		`SELECT module, name, checksum, batch, applied_at FROM %s`,
		r.table(),
	))
	if err != nil {
		return nil, 0, fmt.Errorf("migration: load applied: %w", err)
	}
	defer rows.Close()

	applied := make(map[string]appliedMigration)
	maxBatch := 0
	for rows.Next() {
		var a appliedMigration
		if err := rows.Scan(&a.Module, &a.Name, &a.Checksum, &a.Batch, &a.AppliedAt); err != nil {
			return nil, 0, fmt.Errorf("migration: scan applied: %w", err)
		}
		applied[a.key()] = a
		if a.Batch > maxBatch {
			maxBatch = a.Batch
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("migration: iterate applied: %w", err)
	}
	return applied, maxBatch, nil
}

func (r *Runner) apply(ctx context.Context, conn *pgxpool.Conn, module string, m Migration, sum string, batch int) error {
	insertSQL := fmt.Sprintf(
		`INSERT INTO %s (module, name, checksum, batch) VALUES ($1, $2, $3, $4)`,
		r.table(),
	)

	if m.DisableTransaction {
		if _, err := conn.Exec(ctx, m.Up); err != nil {
			return fmt.Errorf("migration: %s/%s: %w", module, m.Name, err)
		}
		if _, err := conn.Exec(ctx, insertSQL, module, m.Name, sum, batch); err != nil {
			return fmt.Errorf("migration: record %s/%s: %w", module, m.Name, err)
		}
		return nil
	}

	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("migration: begin %s/%s: %w", module, m.Name, err)
	}
	if _, err := tx.Exec(ctx, m.Up); err != nil {
		_ = tx.Rollback(ctx)
		return fmt.Errorf("migration: %s/%s: %w", module, m.Name, err)
	}
	if _, err := tx.Exec(ctx, insertSQL, module, m.Name, sum, batch); err != nil {
		_ = tx.Rollback(ctx)
		return fmt.Errorf("migration: record %s/%s: %w", module, m.Name, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("migration: commit %s/%s: %w", module, m.Name, err)
	}
	return nil
}
