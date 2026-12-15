package database_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baibanser/modra/database"
	"github.com/baibanser/modra/database/raw"
	"github.com/baibanser/modra/testkit"
)

type user struct {
	ID        int64     `db:"id"`
	Name      string    `db:"name"`
	Status    int       `db:"status"`
	Meta      []byte    `db:"meta"`
	CreatedAt time.Time `db:"created_at"`
}

func setupUsers(t *testing.T) *database.DB {
	t.Helper()
	db := testkit.NewDB(t)
	ctx := context.Background()
	_, err := db.Exec(ctx, `
		create table users (
			id bigserial primary key,
			name text not null,
			status int not null default 1,
			meta jsonb not null default '{}'::jsonb,
			created_at timestamptz not null default now()
		)`)
	if err != nil {
		t.Fatalf("create table: %v", err)
	}
	return db
}

func TestDBIntegration(t *testing.T) {
	db := setupUsers(t)
	ctx := context.Background()

	id, err := db.Table("users").InsertGetID(ctx, map[string]any{"name": "alice", "status": 1})
	if err != nil {
		t.Fatalf("InsertGetID: %v", err)
	}
	if id == 0 {
		t.Fatal("expected non-zero id")
	}

	tag, err := db.Table("users").Insert(ctx, map[string]any{"name": "bob", "status": 2})
	if err != nil {
		t.Fatalf("Insert: %v", err)
	}
	if tag.RowsAffected() != 1 {
		t.Fatalf("rows affected = %d", tag.RowsAffected())
	}

	tag, err = db.Table("users").InsertMany(ctx,
		[]string{"name", "status"},
		[][]any{{"carol", 1}, {"dave", 2}},
	)
	if err != nil {
		t.Fatalf("InsertMany: %v", err)
	}
	if tag.RowsAffected() != 2 {
		t.Fatalf("rows affected = %d", tag.RowsAffected())
	}

	var users []user
	if err := db.Table("users").
		Select("id", "name", "status").
		WhereEq("status", 1).
		OrderBy("id", database.Asc).
		Scan(ctx, &users); err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(users) != 2 || users[0].Name != "alice" || users[1].Name != "carol" {
		t.Fatalf("users = %#v", users)
	}

	var one user
	if err := db.Table("users").Select("id", "name", "status").FindByID(ctx, id, &one); err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if one.Name != "alice" || one.ID != id {
		t.Fatalf("one = %#v", one)
	}

	var missing user
	if err := db.Table("users").FindByID(ctx, 99999, &missing); !errors.Is(err, database.ErrNoRows) {
		t.Fatalf("FindByID missing = %v, want ErrNoRows", err)
	}

	var maps []map[string]any
	if err := db.Table("users").Select("id", "name").OrderBy("id", database.Asc).Scan(ctx, &maps); err != nil {
		t.Fatalf("map scan: %v", err)
	}
	if len(maps) != 4 || maps[0]["name"] != "alice" {
		t.Fatalf("maps = %#v", maps)
	}

	var page []user
	meta, err := db.Table("users").OrderBy("id", database.Asc).Paginate(ctx, 2, 2, &page)
	if err != nil {
		t.Fatalf("Paginate: %v", err)
	}
	if meta.Total != 4 || meta.Pages != 2 || meta.Page != 2 || len(page) != 2 {
		t.Fatalf("meta = %#v, page = %#v", meta, page)
	}

	total, err := db.Table("users").WhereEq("status", 1).Count(ctx)
	if err != nil || total != 2 {
		t.Fatalf("Count = %d, %v", total, err)
	}
	exists, err := db.Table("users").WhereEq("name", "alice").Exists(ctx)
	if err != nil || !exists {
		t.Fatalf("Exists = %v, %v", exists, err)
	}

	tag, err = db.Table("users").WhereEq("name", "bob").Update(ctx, map[string]any{"status": 3})
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("Update = %v, %v", tag, err)
	}
	tag, err = db.Table("users").WhereEq("name", "dave").Delete(ctx)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("Delete = %v, %v", tag, err)
	}

	if _, err := db.Table("users").Update(ctx, map[string]any{"status": 0}); !errors.Is(err, database.ErrNoWhere) {
		t.Fatalf("Update without where = %v, want ErrNoWhere", err)
	}
	if _, err := db.Table("users").Delete(ctx); !errors.Is(err, database.ErrNoWhere) {
		t.Fatalf("Delete without where = %v, want ErrNoWhere", err)
	}

	var rawUsers []user
	if err := db.Table("users").
		Select("id", "name").
		WhereRaw(raw.SQL(`lower(name) = ?`, "alice")).
		Scan(ctx, &rawUsers); err != nil {
		t.Fatalf("WhereRaw: %v", err)
	}
	if len(rawUsers) != 1 {
		t.Fatalf("rawUsers = %#v", rawUsers)
	}
}

func TestTransaction(t *testing.T) {
	db := setupUsers(t)
	ctx := context.Background()

	err := db.Transaction(ctx, func(tx *database.Tx) error {
		_, err := tx.Table("users").Insert(ctx, map[string]any{"name": "tx", "status": 1})
		return err
	})
	if err != nil {
		t.Fatalf("commit transaction: %v", err)
	}

	count, err := db.Table("users").WhereEq("name", "tx").Count(ctx)
	if err != nil || count != 1 {
		t.Fatalf("count after commit = %d, %v", count, err)
	}

	err = db.Transaction(ctx, func(tx *database.Tx) error {
		_, err := tx.Table("users").Insert(ctx, map[string]any{"name": "rollback", "status": 1})
		if err != nil {
			return err
		}
		return errors.New("rollback")
	})
	if err == nil {
		t.Fatal("expected transaction error")
	}

	count, err = db.Table("users").WhereEq("name", "rollback").Count(ctx)
	if err != nil || count != 0 {
		t.Fatalf("count after rollback = %d, %v", count, err)
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatalf("Rollback after Commit = %v", err)
	}
	if err := tx.Commit(ctx); err == nil {
		t.Fatal("Commit after Rollback succeeded")
	}
}

func TestTransactionPanicAndCanceledRollback(t *testing.T) {
	db := setupUsers(t)
	ctx := context.Background()

	func() {
		defer func() {
			if recovered := recover(); recovered == nil {
				t.Fatal("expected panic")
			}
		}()
		_ = db.Transaction(ctx, func(tx *database.Tx) error {
			if _, err := tx.Table("users").Insert(ctx, map[string]any{"name": "panic", "status": 1}); err != nil {
				return err
			}
			panic("boom")
		})
	}()
	count, err := db.Table("users").WhereEq("name", "panic").Count(ctx)
	if err != nil || count != 0 {
		t.Fatalf("count after panic = %d, %v", count, err)
	}

	cancelCtx, cancel := context.WithCancel(ctx)
	err = db.Transaction(cancelCtx, func(tx *database.Tx) error {
		if _, err := tx.Table("users").Insert(cancelCtx, map[string]any{"name": "canceled", "status": 1}); err != nil {
			return err
		}
		cancel()
		return errors.New("canceled transaction")
	})
	if err == nil {
		t.Fatal("expected canceled transaction error")
	}
	count, err = db.Table("users").WhereEq("name", "canceled").Count(ctx)
	if err != nil || count != 0 {
		t.Fatalf("count after canceled rollback = %d, %v", count, err)
	}
}

func TestPG18Features(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()

	if _, err := db.Exec(ctx, `create table pg18_users (id uuid primary key default uuidv7(), name text not null)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	var id string
	if err := db.QueryRow(ctx, `insert into pg18_users (name) values ($1) returning id::text`, "a").Scan(&id); err != nil {
		t.Fatalf("uuidv7 insert: %v", err)
	}
	if id == "" {
		t.Fatal("expected uuid")
	}

	if _, err := db.Exec(ctx, `insert into pg18_users (name) values ($1)`, "b"); err != nil {
		t.Fatalf("insert: %v", err)
	}
	var count int64
	if err := db.QueryRow(ctx, `select count(*) from pg18_users`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("count = %d, %v", count, err)
	}
}

func TestScanNullIntoMap(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()
	if _, err := db.Exec(ctx, `create table nullable (id int primary key, note text)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `insert into nullable (id, note) values (1, null)`); err != nil {
		t.Fatal(err)
	}

	var rows []map[string]any
	if err := db.Table("nullable").Select("id", "note").Scan(ctx, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %#v", rows)
	}
	note, ok := rows[0]["note"]
	if !ok {
		t.Fatal("note key missing")
	}
	if note != nil {
		t.Fatalf("note = %#v, want nil", note)
	}
}

func TestInsertGet(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()
	if _, err := db.Exec(ctx, `create table things (id uuid primary key default uuidv7(), name text not null)`); err != nil {
		t.Fatal(err)
	}

	var id string
	if err := db.Table("things").InsertGet(ctx, map[string]any{"name": "a"}, "id", &id); err != nil {
		t.Fatalf("InsertGet: %v", err)
	}
	if id == "" {
		t.Fatal("expected uuid")
	}

	var name string
	if err := db.QueryRow(ctx, `select name from things where id = $1`, id).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "a" {
		t.Fatalf("name = %q", name)
	}
}

func TestCloseIdempotent(t *testing.T) {
	db := testkit.NewDB(t)
	db.Close()
	db.Close()
}
