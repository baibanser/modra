package migration_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/baibanser/modra/database"
	"github.com/baibanser/modra/database/migration"
	"github.com/baibanser/modra/testkit"
)

func tableExists(t *testing.T, db *database.DB, name string) bool {
	t.Helper()
	var exists bool
	if err := db.QueryRow(context.Background(), `select to_regclass($1) is not null`, name).Scan(&exists); err != nil {
		t.Fatalf("to_regclass(%q): %v", name, err)
	}
	return exists
}

func sqlChecksum(sql string) string {
	sum := sha256.Sum256([]byte(sql))
	return hex.EncodeToString(sum[:])
}

func TestRunnerDownBatches(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()

	first := migration.Source{
		Module: "app",
		Migrations: []migration.Migration{
			{Name: "001_one", Up: `create table one (id bigint primary key)`, Down: `drop table one`},
		},
	}
	second := migration.Source{
		Module: "app",
		Migrations: []migration.Migration{
			{Name: "002_two", Up: `create table two (id bigint primary key)`, Down: `drop table two`},
		},
	}
	runner := migration.NewRunner(db)
	if err := runner.Up(ctx, first); err != nil {
		t.Fatalf("first Up: %v", err)
	}
	if err := runner.Up(ctx, second); err != nil {
		t.Fatalf("second Up: %v", err)
	}
	statuses, err := runner.Status(ctx, first, second)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !statuses[0].Applied || statuses[0].Batch != 1 || !statuses[1].Applied || statuses[1].Batch != 2 {
		t.Fatalf("statuses = %#v", statuses)
	}

	if err := runner.Down(ctx, 1, first, second); err != nil {
		t.Fatalf("Down(1): %v", err)
	}
	if tableExists(t, db, "two") {
		t.Fatal("two still exists after Down(1)")
	}
	if !tableExists(t, db, "one") {
		t.Fatal("one was rolled back by Down(1)")
	}
	statuses, err = runner.Status(ctx, first, second)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !statuses[0].Applied || statuses[1].Applied {
		t.Fatalf("statuses after Down(1) = %#v", statuses)
	}

	if err := runner.Down(ctx, 0, first, second); err != nil {
		t.Fatalf("Down(0): %v", err)
	}
	if tableExists(t, db, "one") {
		t.Fatal("one still exists after Down(0)")
	}
	statuses, err = runner.Status(ctx, first, second)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if statuses[0].Applied || statuses[1].Applied {
		t.Fatalf("statuses after Down(0) = %#v", statuses)
	}

	if err := runner.Up(ctx, first, second); err != nil {
		t.Fatalf("Up after Down: %v", err)
	}
	if !tableExists(t, db, "one") || !tableExists(t, db, "two") {
		t.Fatal("tables missing after re-Up")
	}
}

func TestRunnerDownReverseModuleOrder(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()

	alpha := migration.Source{
		Module: "alpha",
		Migrations: []migration.Migration{
			{Name: "001_a", Up: `create table mig_a (id bigint primary key)`, Down: `drop table mig_a`},
		},
	}
	beta := migration.Source{
		Module: "beta",
		Migrations: []migration.Migration{
			{
				Name: "001_b",
				Up:   `create table mig_b (id bigint primary key, a_id bigint not null references mig_a(id))`,
				Down: `drop table mig_b`,
			},
		},
	}

	runner := migration.NewRunner(db)
	if err := runner.Up(ctx, alpha, beta); err != nil {
		t.Fatalf("Up: %v", err)
	}
	if err := runner.Down(ctx, 0, alpha, beta); err != nil {
		t.Fatalf("Down must run in reverse id order: %v", err)
	}
	if tableExists(t, db, "mig_a") || tableExists(t, db, "mig_b") {
		t.Fatal("migration tables still exist")
	}
}

func TestRunnerDownErrors(t *testing.T) {
	t.Run("no applied migrations", func(t *testing.T) {
		db := testkit.NewDB(t)
		runner := migration.NewRunner(db)
		if err := runner.Down(context.Background(), 0); err == nil || !strings.Contains(err.Error(), "no applied migrations") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("empty down sql", func(t *testing.T) {
		db := testkit.NewDB(t)
		ctx := context.Background()
		source := migration.Source{Module: "app", Migrations: []migration.Migration{
			{Name: "001", Up: `create table empty_down (id int)`},
		}}
		runner := migration.NewRunner(db)
		if err := runner.Up(ctx, source); err != nil {
			t.Fatalf("Up: %v", err)
		}
		if err := runner.Down(ctx, 0, source); err == nil || !strings.Contains(err.Error(), "empty Down SQL") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("missing source", func(t *testing.T) {
		db := testkit.NewDB(t)
		ctx := context.Background()
		source := migration.Source{Module: "app", Migrations: []migration.Migration{
			{Name: "001", Up: `create table missing_source (id int)`, Down: `drop table missing_source`},
		}}
		runner := migration.NewRunner(db)
		if err := runner.Up(ctx, source); err != nil {
			t.Fatalf("Up: %v", err)
		}
		if err := runner.Down(ctx, 0); err == nil || !strings.Contains(err.Error(), "no source") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("dirty", func(t *testing.T) {
		db := testkit.NewDB(t)
		ctx := context.Background()
		source := migration.Source{Module: "app", Migrations: []migration.Migration{
			{Name: "001", Up: `create table dirty_table (id int)`, Down: `drop table dirty_table`},
		}}
		runner := migration.NewRunner(db)
		if err := runner.Up(ctx, source); err != nil {
			t.Fatalf("Up: %v", err)
		}
		if _, err := db.Exec(ctx, `update modra_migrations set dirty = true`); err != nil {
			t.Fatalf("mark dirty: %v", err)
		}
		if err := runner.Down(ctx, 0, source); err == nil || !strings.Contains(err.Error(), "dirty") {
			t.Fatalf("Down error = %v", err)
		}
		if err := runner.Up(ctx, source); err == nil || !strings.Contains(err.Error(), "dirty") {
			t.Fatalf("Up error = %v", err)
		}
	})

	t.Run("down checksum", func(t *testing.T) {
		db := testkit.NewDB(t)
		ctx := context.Background()
		source := migration.Source{Module: "app", Migrations: []migration.Migration{
			{Name: "001", Up: `create table sum_table (id int)`, Down: `drop table sum_table`},
		}}
		runner := migration.NewRunner(db)
		if err := runner.Up(ctx, source); err != nil {
			t.Fatalf("Up: %v", err)
		}
		changed := migration.Source{Module: "app", Migrations: []migration.Migration{
			{Name: "001", Up: `create table sum_table (id int)`, Down: `drop table sum_table cascade`},
		}}
		if err := runner.Down(ctx, 0, changed); err == nil || !strings.Contains(err.Error(), "down checksum changed") {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestRunnerNonTransactionalDirty(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()

	source := migration.Source{Module: "app", Migrations: []migration.Migration{
		{
			Name:               "001_bad",
			Up:                 `select missing_function()`,
			Down:               `select 1`,
			DisableTransaction: true,
		},
	}}
	runner := migration.NewRunner(db)
	if err := runner.Up(ctx, source); err == nil {
		t.Fatal("Up with failing SQL succeeded")
	}
	statuses, err := runner.Status(ctx, source)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(statuses) != 1 || !statuses[0].Applied || !statuses[0].Dirty {
		t.Fatalf("statuses = %#v", statuses)
	}
	if err := runner.Up(ctx, source); err == nil || !strings.Contains(err.Error(), "dirty") {
		t.Fatalf("second Up error = %v", err)
	}
}

func TestRunnerLegacyVersionTable(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()

	if _, err := db.Exec(ctx, `
		create table modra_migrations (
			module text not null,
			name text not null,
			checksum text not null,
			batch integer not null,
			applied_at timestamptz not null default now(),
			primary key (module, name)
		)`); err != nil {
		t.Fatalf("create legacy table: %v", err)
	}
	upSQL := `create table legacy_posts (id bigserial primary key)`
	if _, err := db.Exec(ctx, upSQL); err != nil {
		t.Fatalf("create legacy table target: %v", err)
	}
	if _, err := db.Exec(ctx,
		`insert into modra_migrations (module, name, checksum, batch) values ($1, $2, $3, $4)`,
		"app", "001_legacy", sqlChecksum(upSQL), 1); err != nil {
		t.Fatalf("insert legacy row: %v", err)
	}

	source := migration.Source{Module: "app", Migrations: []migration.Migration{
		{Name: "001_legacy", Up: upSQL, Down: `drop table legacy_posts`},
	}}
	runner := migration.NewRunner(db)
	statuses, err := runner.Status(ctx, source)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(statuses) != 1 || !statuses[0].Applied || statuses[0].Dirty {
		t.Fatalf("statuses = %#v", statuses)
	}
	if err := runner.Down(ctx, 0, source); err != nil {
		t.Fatalf("Down on legacy table: %v", err)
	}
	if tableExists(t, db, "legacy_posts") {
		t.Fatal("legacy_posts still exists")
	}
}

func TestRunnerUpPreflightIsAtomic(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()
	sources := []migration.Source{
		{
			Module: "app",
			Migrations: []migration.Migration{
				{Name: "001_first", Up: `create table preflight_first (id int)`, Down: `drop table preflight_first`},
			},
		},
		{
			Module: "app",
			Migrations: []migration.Migration{
				{Name: "002_bad", Up: ``},
			},
		},
	}
	err := migration.NewRunner(db).Up(ctx, sources...)
	if err == nil || !strings.Contains(err.Error(), "empty Up") {
		t.Fatalf("Up error = %v, want empty Up error", err)
	}
	if tableExists(t, db, "preflight_first") {
		t.Fatal("preflight failure applied an earlier migration")
	}
}

func TestRunnerStatusReadOnlyAndDownDrift(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()
	source := migration.Source{Module: "app", Migrations: []migration.Migration{
		{Name: "001_cli", Up: `create table read_only_posts (id int)`, Down: `drop table read_only_posts`},
	}}
	runner := migration.NewRunner(db)
	statuses, err := runner.Status(ctx, source)
	if err != nil {
		t.Fatalf("Status on fresh db: %v", err)
	}
	if len(statuses) != 1 || statuses[0].Applied {
		t.Fatalf("fresh statuses = %#v", statuses)
	}
	if tableExists(t, db, "modra_migrations") {
		t.Fatal("Status created the version table")
	}
	if err := runner.Up(ctx, source); err != nil {
		t.Fatalf("Up: %v", err)
	}

	changed := migration.Source{Module: "app", Migrations: []migration.Migration{
		{Name: "001_cli", Up: `create table read_only_posts (id int)`, Down: `drop table read_only_posts cascade`},
	}}
	var out bytes.Buffer
	if err := migration.RunCLI(ctx, db, []migration.Source{changed}, []string{"status", "--json"}, &out); err != nil {
		t.Fatalf("status CLI: %v", err)
	}
	var entries []cliStatus
	if err := json.Unmarshal(out.Bytes(), &entries); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if len(entries) != 1 || !entries[0].Drift {
		t.Fatalf("down drift entries = %#v", entries)
	}
	if err := runner.Up(ctx, changed); err == nil || !strings.Contains(err.Error(), "down checksum changed") {
		t.Fatalf("Up with changed Down err = %v, want down checksum changed", err)
	}
}

func TestRunnerSchemaQualifiedVersionTable(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()
	const schemaName = "mig_qualified_test"
	if _, err := db.Exec(ctx, `DROP SCHEMA IF EXISTS `+schemaName+` CASCADE`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `CREATE SCHEMA `+schemaName); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DROP SCHEMA IF EXISTS `+schemaName+` CASCADE`)
	})
	runner := migration.NewRunner(db)
	runner.Table = schemaName + ".modra_migrations"
	source := migration.Source{Module: "app", Migrations: []migration.Migration{
		{Name: "001_schema", Up: `create table schema_qualified_posts (id int)`, Down: `drop table schema_qualified_posts`},
	}}
	if err := runner.Up(ctx, source); err != nil {
		t.Fatalf("Up: %v", err)
	}
	if !tableExists(t, db, schemaName+".modra_migrations") {
		t.Fatal("schema-qualified version table missing")
	}
	statuses, err := runner.Status(ctx, source)
	if err != nil || len(statuses) != 1 || !statuses[0].Applied {
		t.Fatalf("Status = %#v, %v", statuses, err)
	}
	if err := runner.Down(ctx, 0, source); err != nil {
		t.Fatalf("Down: %v", err)
	}
}

func TestRunnerLockTimeout(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()

	const lockKey = int64(0x4D4F4452414D4947)
	conn, err := db.Pgx().Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "select pg_advisory_lock($1)", lockKey); err != nil {
		t.Fatalf("hold lock: %v", err)
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = conn.Exec(unlockCtx, "select pg_advisory_unlock($1)", lockKey)
	}()

	blockedCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	start := time.Now()
	err = migration.NewRunner(db).Up(blockedCtx, migration.Source{Module: "app", Migrations: []migration.Migration{
		{Name: "001", Up: `select 1`},
	}})
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("Up succeeded while the advisory lock was held")
	}
	if elapsed < 4*time.Second {
		t.Fatalf("Up returned too quickly (%v): %v", elapsed, err)
	}
	if elapsed > 7*time.Second {
		t.Fatalf("Up ignored lock_timeout (%v): %v", elapsed, err)
	}
}

type cliStatus struct {
	Module    string `json:"module"`
	Name      string `json:"name"`
	Applied   bool   `json:"applied"`
	Dirty     bool   `json:"dirty"`
	Drift     bool   `json:"drift"`
	Batch     int    `json:"batch"`
	AppliedAt string `json:"applied_at"`
}

func TestRunCLI(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()
	source := migration.Source{Module: "app", Migrations: []migration.Migration{
		{Name: "001_cli", Up: `create table cli_posts (id bigint primary key)`, Down: `drop table cli_posts`},
	}}
	sources := []migration.Source{source}

	var out bytes.Buffer
	if err := migration.RunCLI(ctx, db, sources, []string{"migrate"}, &out); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if !strings.Contains(out.String(), "migrate: ok") {
		t.Fatalf("migrate output = %q", out.String())
	}

	out.Reset()
	if err := migration.RunCLI(ctx, db, sources, []string{"status", "--json"}, &out); err != nil {
		t.Fatalf("status: %v", err)
	}
	var entries []cliStatus
	if err := json.Unmarshal(out.Bytes(), &entries); err != nil {
		t.Fatalf("decode status JSON: %v\n%s", err, out.String())
	}
	if len(entries) != 1 || entries[0].Module != "app" || entries[0].Name != "001_cli" ||
		!entries[0].Applied || entries[0].Dirty || entries[0].Drift || entries[0].Batch != 1 || entries[0].AppliedAt == "" {
		t.Fatalf("entries = %#v", entries)
	}

	out.Reset()
	if err := migration.RunCLI(ctx, db, sources, []string{"status"}, &out); err != nil {
		t.Fatalf("status text: %v", err)
	}
	if !strings.Contains(out.String(), "MODULE") || !strings.Contains(out.String(), "001_cli") {
		t.Fatalf("status output = %q", out.String())
	}

	drifted := []migration.Source{{Module: "app", Migrations: []migration.Migration{
		{Name: "001_cli", Up: `create table cli_posts (id bigint primary key, title text)`, Down: `drop table cli_posts`},
	}}}
	out.Reset()
	if err := migration.RunCLI(ctx, db, drifted, []string{"status", "--json"}, &out); err != nil {
		t.Fatalf("drift status: %v", err)
	}
	if err := json.Unmarshal(out.Bytes(), &entries); err != nil {
		t.Fatalf("decode drift JSON: %v", err)
	}
	if len(entries) != 1 || !entries[0].Drift {
		t.Fatalf("drift entries = %#v", entries)
	}

	out.Reset()
	if err := migration.RunCLI(ctx, db, sources, []string{"rollback", "--step", "1"}, &out); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if !strings.Contains(out.String(), "rollback: ok") {
		t.Fatalf("rollback output = %q", out.String())
	}
	if tableExists(t, db, "cli_posts") {
		t.Fatal("cli_posts still exists after rollback")
	}

	if err := migration.RunCLI(ctx, db, sources, []string{"unknown"}, &out); err == nil {
		t.Fatal("unknown command succeeded")
	}
	if err := migration.RunCLI(ctx, db, sources, []string{"rollback", "--step"}, &out); err == nil {
		t.Fatal("missing step value succeeded")
	}
	if err := migration.RunCLI(ctx, db, sources, []string{"migrate", "extra"}, &out); err == nil {
		t.Fatal("migrate with extra args succeeded")
	}
}
