package migration

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/baibanser/modra/database"
)

const (
	defaultTable    = "modra_migrations"
	advisoryLockKey = int64(0x4D4F4452414D4947)
	lockTimeout     = 5 * time.Second
)

type appliedMigration struct {
	ID           int64
	Module       string
	Name         string
	Checksum     string
	DownChecksum string
	Batch        int
	AppliedAt    time.Time
	Dirty        bool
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
	if parts := strings.Split(name, "."); len(parts) == 2 && parts[0] != "" && parts[1] != "" {
		return pgx.Identifier{parts[0], parts[1]}.Sanitize()
	}
	return pgx.Identifier{name}.Sanitize()
}

type pendingMigration struct {
	module  string
	m       Migration
	key     string
	upSum   string
	downSum string
}

// Up applies all pending migrations in source order.
func (r *Runner) Up(ctx context.Context, sources ...Source) error {
	return r.withLock(ctx, func(conn *pgxpool.Conn) error {
		applied, _, maxBatch, err := r.loadApplied(ctx, conn)
		if err != nil {
			return err
		}

		var pending []pendingMigration
		seen := make(map[string]bool)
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
				if seen[key] {
					return fmt.Errorf("migration: duplicate migration %s", key)
				}
				seen[key] = true
				sum := checksum(m.Up)
				downSum := checksum(m.Down)
				if existing, ok := applied[key]; ok {
					if existing.Dirty {
						return fmt.Errorf("migration: %s is dirty; manual intervention required", key)
					}
					if existing.Checksum != sum {
						return fmt.Errorf("migration: %s checksum changed", key)
					}
					if existing.DownChecksum != "" && existing.DownChecksum != downSum {
						return fmt.Errorf("migration: %s down checksum changed", key)
					}
					continue
				}
				pending = append(pending, pendingMigration{
					module:  source.Module,
					m:       m,
					key:     key,
					upSum:   sum,
					downSum: downSum,
				})
			}
		}

		batch := maxBatch + 1
		for _, p := range pending {
			if err := r.apply(ctx, conn, p.module, p.m, p.upSum, p.downSum, batch); err != nil {
				return err
			}
		}
		return nil
	})
}

// Down rolls back migrations. step <= 0 rolls back the last batch, step > 0
// rolls back the most recent step migrations.
func (r *Runner) Down(ctx context.Context, step int, sources ...Source) error {
	return r.withLock(ctx, func(conn *pgxpool.Conn) error {
		lookup := make(map[string]Migration)
		seen := make(map[string]bool)
		for _, source := range sources {
			if source.Module == "" {
				return errors.New("migration: empty module name")
			}
			for _, m := range source.Migrations {
				if m.Name == "" {
					return fmt.Errorf("migration: %s has empty migration name", source.Module)
				}
				key := source.Module + "/" + m.Name
				if seen[key] {
					return fmt.Errorf("migration: duplicate migration %s", key)
				}
				seen[key] = true
				lookup[key] = m
			}
		}

		_, list, maxBatch, err := r.loadApplied(ctx, conn)
		if err != nil {
			return err
		}
		if len(list) == 0 {
			return errors.New("migration: no applied migrations")
		}
		sort.Slice(list, func(i, j int) bool { return list[i].ID > list[j].ID })

		var targets []appliedMigration
		if step <= 0 {
			for _, a := range list {
				if a.Batch == maxBatch {
					targets = append(targets, a)
				}
			}
		} else {
			if step > len(list) {
				step = len(list)
			}
			targets = append(targets, list[:step]...)
		}

		for _, a := range targets {
			key := a.key()
			if a.Dirty {
				return fmt.Errorf("migration: %s is dirty; manual intervention required", key)
			}
			m, ok := lookup[key]
			if !ok {
				return fmt.Errorf("migration: no source for %s", key)
			}
			if m.Down == "" {
				return fmt.Errorf("migration: %s has empty Down SQL", key)
			}
			if a.DownChecksum != "" && a.DownChecksum != checksum(m.Down) {
				return fmt.Errorf("migration: %s down checksum changed", key)
			}
		}

		for _, a := range targets {
			if err := r.rollback(ctx, conn, a.Module, lookup[a.key()]); err != nil {
				return err
			}
		}
		return nil
	})
}

type statusDetail struct {
	Status    Status
	DownDrift bool
}

// Status returns the applied/pending state for the given sources.
func (r *Runner) Status(ctx context.Context, sources ...Source) ([]Status, error) {
	details, err := r.statusDetails(ctx, sources...)
	if err != nil {
		return nil, err
	}
	if len(details) == 0 {
		return nil, nil
	}
	out := make([]Status, len(details))
	for i, detail := range details {
		out[i] = detail.Status
	}
	return out, nil
}

func (r *Runner) statusDetails(ctx context.Context, sources ...Source) ([]statusDetail, error) {
	if r == nil || r.DB == nil {
		return nil, errors.New("migration: nil database")
	}
	conn, err := r.DB.Pgx().Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("migration: acquire connection: %w", err)
	}
	defer conn.Release()

	applied, err := r.loadAppliedReadOnly(ctx, conn)
	if err != nil {
		return nil, err
	}
	var out []statusDetail
	for _, source := range sources {
		for _, m := range source.Migrations {
			key := source.Module + "/" + m.Name
			st := Status{
				Module:   source.Module,
				Name:     m.Name,
				Checksum: checksum(m.Up),
			}
			downDrift := false
			if a, ok := applied[key]; ok {
				st.Applied = true
				st.Dirty = a.Dirty
				st.AppliedChecksum = a.Checksum
				st.Batch = a.Batch
				st.AppliedAt = a.AppliedAt
				downDrift = a.DownChecksum != "" && a.DownChecksum != checksum(m.Down)
			}
			out = append(out, statusDetail{Status: st, DownDrift: downDrift})
		}
	}
	return out, nil
}

func (r *Runner) loadAppliedReadOnly(ctx context.Context, conn *pgxpool.Conn) (map[string]appliedMigration, error) {
	var exists bool
	if err := conn.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, r.table()).Scan(&exists); err != nil {
		return nil, fmt.Errorf("migration: check version table: %w", err)
	}
	if !exists {
		return make(map[string]appliedMigration), nil
	}
	applied, _, _, err := r.loadApplied(ctx, conn)
	if err != nil {
		return nil, err
	}
	return applied, nil
}

func (r *Runner) withLock(ctx context.Context, fn func(*pgxpool.Conn) error) error {
	if r.DB == nil {
		return errors.New("migration: nil database")
	}

	conn, err := r.DB.Pgx().Acquire(ctx)
	if err != nil {
		return fmt.Errorf("migration: acquire connection: %w", err)
	}
	locked := false
	defer func() {
		resetCtx, cancel := context.WithTimeout(context.Background(), lockTimeout)
		defer cancel()
		resetFailed := false
		if locked {
			if _, err := conn.Exec(resetCtx, "SELECT pg_advisory_unlock($1)", advisoryLockKey); err != nil {
				resetFailed = true
			}
		}
		if _, err := conn.Exec(resetCtx, "SET lock_timeout = DEFAULT"); err != nil {
			resetFailed = true
		}
		if resetFailed {
			if raw := conn.Hijack(); raw != nil {
				_ = raw.Close(resetCtx)
			}
			return
		}
		conn.Release()
	}()

	if _, err := conn.Exec(ctx, fmt.Sprintf("SET lock_timeout = '%dms'", lockTimeout.Milliseconds())); err != nil {
		return fmt.Errorf("migration: set lock timeout: %w", err)
	}
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", advisoryLockKey); err != nil {
		return fmt.Errorf("migration: acquire lock: %w", err)
	}
	locked = true

	if err := r.ensureTable(ctx, conn); err != nil {
		return err
	}
	return fn(conn)
}

func (r *Runner) ensureTable(ctx context.Context, conn *pgxpool.Conn) error {
	createSQL := fmt.Sprintf(`
CREATE TABLE IF NOT EXISTS %s (
    module text NOT NULL,
    name text NOT NULL,
    checksum text NOT NULL,
    batch integer NOT NULL,
    applied_at timestamptz NOT NULL DEFAULT now(),
    id bigint GENERATED BY DEFAULT AS IDENTITY,
    dirty boolean NOT NULL DEFAULT false,
    down_checksum text,
    PRIMARY KEY (module, name)
)`, r.table())
	if _, err := conn.Exec(ctx, createSQL); err != nil {
		return fmt.Errorf("migration: create version table: %w", err)
	}

	upgrades := []string{
		fmt.Sprintf(`ALTER TABLE %s ADD COLUMN IF NOT EXISTS id bigint GENERATED BY DEFAULT AS IDENTITY`, r.table()),
		fmt.Sprintf(`ALTER TABLE %s ADD COLUMN IF NOT EXISTS dirty boolean NOT NULL DEFAULT false`, r.table()),
		fmt.Sprintf(`ALTER TABLE %s ADD COLUMN IF NOT EXISTS down_checksum text`, r.table()),
	}
	for _, sql := range upgrades {
		if _, err := conn.Exec(ctx, sql); err != nil {
			return fmt.Errorf("migration: upgrade version table: %w", err)
		}
	}
	return nil
}

func (r *Runner) loadApplied(ctx context.Context, conn *pgxpool.Conn) (map[string]appliedMigration, []appliedMigration, int, error) {
	rows, err := conn.Query(ctx, fmt.Sprintf(
		`SELECT COALESCE((to_jsonb(t)->>'id')::bigint, 0),
		        t.module, t.name, t.checksum,
		        COALESCE(to_jsonb(t)->>'down_checksum', ''),
		        t.batch, t.applied_at,
		        COALESCE((to_jsonb(t)->>'dirty')::boolean, false)
		 FROM %s t`,
		r.table(),
	))
	if err != nil {
		return nil, nil, 0, fmt.Errorf("migration: load applied: %w", err)
	}
	defer rows.Close()

	applied := make(map[string]appliedMigration)
	list := make([]appliedMigration, 0)
	maxBatch := 0
	for rows.Next() {
		var a appliedMigration
		if err := rows.Scan(&a.ID, &a.Module, &a.Name, &a.Checksum, &a.DownChecksum, &a.Batch, &a.AppliedAt, &a.Dirty); err != nil {
			return nil, nil, 0, fmt.Errorf("migration: scan applied: %w", err)
		}
		applied[a.key()] = a
		list = append(list, a)
		if a.Batch > maxBatch {
			maxBatch = a.Batch
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, 0, fmt.Errorf("migration: iterate applied: %w", err)
	}
	return applied, list, maxBatch, nil
}

func (r *Runner) apply(ctx context.Context, conn *pgxpool.Conn, module string, m Migration, upSum, downSum string, batch int) error {
	insertSQL := fmt.Sprintf(
		`INSERT INTO %s (module, name, checksum, batch, down_checksum) VALUES ($1, $2, $3, $4, $5)`,
		r.table(),
	)

	if m.DisableTransaction {
		dirtySQL := fmt.Sprintf(
			`INSERT INTO %s (module, name, checksum, batch, down_checksum, dirty) VALUES ($1, $2, $3, $4, $5, true)`,
			r.table(),
		)
		if _, err := conn.Exec(ctx, dirtySQL, module, m.Name, upSum, batch, downSum); err != nil {
			return fmt.Errorf("migration: record %s/%s: %w", module, m.Name, err)
		}
		if _, err := conn.Exec(ctx, m.Up); err != nil {
			return fmt.Errorf("migration: %s/%s: %w", module, m.Name, err)
		}
		cleanSQL := fmt.Sprintf(`UPDATE %s SET dirty = false WHERE module = $1 AND name = $2`, r.table())
		if _, err := conn.Exec(ctx, cleanSQL, module, m.Name); err != nil {
			return fmt.Errorf("migration: clear dirty %s/%s: %w", module, m.Name, err)
		}
		return nil
	}

	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("migration: begin %s/%s: %w", module, m.Name, err)
	}
	if _, err := tx.Exec(ctx, m.Up); err != nil {
		rollbackTx(tx)
		return fmt.Errorf("migration: %s/%s: %w", module, m.Name, err)
	}
	if _, err := tx.Exec(ctx, insertSQL, module, m.Name, upSum, batch, downSum); err != nil {
		rollbackTx(tx)
		return fmt.Errorf("migration: record %s/%s: %w", module, m.Name, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("migration: commit %s/%s: %w", module, m.Name, err)
	}
	return nil
}

func (r *Runner) rollback(ctx context.Context, conn *pgxpool.Conn, module string, m Migration) error {
	deleteSQL := fmt.Sprintf(`DELETE FROM %s WHERE module = $1 AND name = $2`, r.table())

	if m.DisableTransaction {
		dirtySQL := fmt.Sprintf(`UPDATE %s SET dirty = true WHERE module = $1 AND name = $2`, r.table())
		if _, err := conn.Exec(ctx, dirtySQL, module, m.Name); err != nil {
			return fmt.Errorf("migration: mark dirty %s/%s: %w", module, m.Name, err)
		}
		if _, err := conn.Exec(ctx, m.Down); err != nil {
			return fmt.Errorf("migration: down %s/%s: %w", module, m.Name, err)
		}
		if _, err := conn.Exec(ctx, deleteSQL, module, m.Name); err != nil {
			return fmt.Errorf("migration: remove %s/%s: %w", module, m.Name, err)
		}
		return nil
	}

	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("migration: begin down %s/%s: %w", module, m.Name, err)
	}
	if _, err := tx.Exec(ctx, m.Down); err != nil {
		rollbackTx(tx)
		return fmt.Errorf("migration: down %s/%s: %w", module, m.Name, err)
	}
	if _, err := tx.Exec(ctx, deleteSQL, module, m.Name); err != nil {
		rollbackTx(tx)
		return fmt.Errorf("migration: remove %s/%s: %w", module, m.Name, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("migration: commit down %s/%s: %w", module, m.Name, err)
	}
	return nil
}

func rollbackTx(tx pgx.Tx) {
	ctx, cancel := context.WithTimeout(context.Background(), lockTimeout)
	defer cancel()
	_ = tx.Rollback(ctx)
}
