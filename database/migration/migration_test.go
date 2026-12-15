package migration_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/baibanser/modra/database/migration"
	"github.com/baibanser/modra/testkit"
)

func TestRunnerUpAndStatus(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()

	source := migration.Source{
		Module: "blog",
		Migrations: []migration.Migration{
			{
				Name: "001_create_posts",
				Up:   `create table posts (id bigserial primary key, title text not null)`,
				Down: `drop table posts`,
			},
		},
	}

	runner := migration.NewRunner(db)
	if err := runner.Up(ctx, source); err != nil {
		t.Fatalf("Up: %v", err)
	}
	if _, err := db.Exec(ctx, `insert into posts (title) values ('a')`); err != nil {
		t.Fatalf("insert: %v", err)
	}

	// Re-running must be a no-op.
	if err := runner.Up(ctx, source); err != nil {
		t.Fatalf("second Up: %v", err)
	}
	var count int64
	if err := db.QueryRow(ctx, `select count(*) from posts`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("count = %d, %v", count, err)
	}

	statuses, err := runner.Status(ctx, source)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(statuses) != 1 || !statuses[0].Applied || statuses[0].Batch != 1 {
		t.Fatalf("statuses = %#v", statuses)
	}
}

func TestRunnerChecksumChange(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()

	first := migration.Source{
		Module: "blog",
		Migrations: []migration.Migration{
			{Name: "001_create_posts", Up: `create table posts (id bigserial primary key)`},
		},
	}
	runner := migration.NewRunner(db)
	if err := runner.Up(ctx, first); err != nil {
		t.Fatalf("Up: %v", err)
	}

	changed := migration.Source{
		Module: "blog",
		Migrations: []migration.Migration{
			{Name: "001_create_posts", Up: `create table posts (id bigserial primary key, title text)`},
		},
	}
	err := runner.Up(ctx, changed)
	if err == nil || !strings.Contains(err.Error(), "checksum changed") {
		t.Fatalf("error = %v, want checksum change", err)
	}
}

func TestRunnerDisableTransaction(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()

	sources := []migration.Source{
		{
			Module: "blog",
			Migrations: []migration.Migration{
				{Name: "001_create_posts", Up: `create table posts (id bigserial primary key, title text not null)`},
			},
		},
		{
			Module: "blog",
			Migrations: []migration.Migration{
				{
					Name:               "002_posts_title_idx",
					Up:                 `create index concurrently posts_title_idx on posts (title)`,
					DisableTransaction: true,
				},
			},
		},
	}

	runner := migration.NewRunner(db)
	if err := runner.Up(ctx, sources...); err != nil {
		t.Fatalf("Up: %v", err)
	}
}

func TestRunnerLockTimeoutRestoresConnectionState(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()

	const lockKey = int64(0x4D4F4452414D4947)
	holder, err := db.Pgx().Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := holder.Exec(ctx, "SELECT pg_advisory_lock($1)", lockKey); err != nil {
		holder.Release()
		t.Fatal(err)
	}

	runner := migration.NewRunner(db)
	shortCtx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	err = runner.Up(shortCtx, migration.Source{
		Module: "locktest",
		Migrations: []migration.Migration{
			{Name: "001_create", Up: `create table lock_test_table (id int)`},
		},
	})
	cancel()
	if err == nil {
		t.Fatal("Up succeeded while advisory lock was held")
	}

	if _, err := holder.Exec(ctx, "SELECT pg_advisory_unlock($1)", lockKey); err != nil {
		holder.Release()
		t.Fatal(err)
	}
	holder.Release()

	for i := 0; i < 10; i++ {
		acquireCtx, acquireCancel := context.WithTimeout(ctx, 200*time.Millisecond)
		conn, err := db.Pgx().Acquire(acquireCtx)
		acquireCancel()
		if err != nil {
			break
		}
		var lockTimeout string
		if err := conn.QueryRow(ctx, "SHOW lock_timeout").Scan(&lockTimeout); err != nil {
			conn.Release()
			t.Fatal(err)
		}
		conn.Release()
		if lockTimeout != "0" && lockTimeout != "0ms" {
			t.Fatalf("pooled connection kept lock_timeout=%q", lockTimeout)
		}
	}
}
