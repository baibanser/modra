package database

import (
	"errors"
	"strings"
	"testing"

	"github.com/baibanser/modra/database/raw"
)

func TestBuildSelect(t *testing.T) {
	q := newQuery(nil, "users").
		Select("id", "name").
		WhereEq("status", 1).
		OrderBy("id", Desc).
		Limit(10).
		Offset(20)

	sql, args := q.ToSQL()
	want := `SELECT "id", "name" FROM "users" WHERE "status" = $1 ORDER BY "id" DESC LIMIT $2 OFFSET $3`
	if sql != want {
		t.Fatalf("sql = %q\nwant %q", sql, want)
	}
	if len(args) != 3 || args[0] != 1 || args[1] != 10 || args[2] != 20 {
		t.Fatalf("args = %#v", args)
	}
}

func TestBuildWhereVariants(t *testing.T) {
	q := newQuery(nil, "users").
		WhereOp("age", OpGte, 18).
		WhereIn("id", 1, 2, 3).
		WhereNull("deleted_at").
		WhereBetween("created_at", "a", "b")

	sql, args := q.ToSQL()
	want := `SELECT * FROM "users" WHERE "age" >= $1 AND "id" IN ($2, $3, $4) AND "deleted_at" IS NULL AND "created_at" BETWEEN $5 AND $6`
	if sql != want {
		t.Fatalf("sql = %q\nwant %q", sql, want)
	}
	if len(args) != 6 {
		t.Fatalf("args = %#v", args)
	}
}

func TestBuildOrAndRaw(t *testing.T) {
	q := newQuery(nil, "users").
		WhereEq("a", 1).
		OrWhereEq("b", 2).
		OrWhereRaw(raw.SQL(`LOWER(name) = ?`, "x"))

	sql, args := q.ToSQL()
	want := `SELECT * FROM "users" WHERE ("a" = $1 OR "b" = $2 OR LOWER(name) = $3)`
	if sql != want {
		t.Fatalf("sql = %q\nwant %q", sql, want)
	}
	if len(args) != 3 || args[2] != "x" {
		t.Fatalf("args = %#v", args)
	}
}

func TestBuildOrConditionGroups(t *testing.T) {
	q := newQuery(nil, "posts").
		WhereEq("id", 1).
		OrWhereEq("owner_id", 2).
		WhereNull("deleted_at")

	sql, args := q.ToSQL()
	want := `SELECT * FROM "posts" WHERE ("id" = $1 OR "owner_id" = $2) AND "deleted_at" IS NULL`
	if sql != want {
		t.Fatalf("sql = %q\nwant %q", sql, want)
	}
	if len(args) != 2 || args[0] != 1 || args[1] != 2 {
		t.Fatalf("args = %#v", args)
	}

	q = newQuery(nil, "users").
		WhereEq("a", 1).
		WhereEq("b", 2).
		OrWhereEq("c", 3)
	sql, _ = q.ToSQL()
	want = `SELECT * FROM "users" WHERE "a" = $1 AND ("b" = $2 OR "c" = $3)`
	if sql != want {
		t.Fatalf("sql = %q\nwant %q", sql, want)
	}
}

func TestBuildJoinGroupHaving(t *testing.T) {
	q := newQuery(nil, "users").
		Select("users.id").
		SelectRaw(raw.SQL("COUNT(*) AS total")).
		Join("profiles", raw.SQL("profiles.user_id = users.id")).
		WhereEq("users.status", 1).
		GroupBy("users.id").
		Having(raw.SQL("COUNT(*) > ?", 1)).
		OrderByRaw(raw.Order("total DESC"))

	sql, args, err := buildSelect(q)
	if err != nil {
		t.Fatalf("buildSelect: %v", err)
	}
	want := `SELECT "users"."id", COUNT(*) AS total FROM "users" JOIN "profiles" ON profiles.user_id = users.id WHERE "users"."status" = $1 GROUP BY "users"."id" HAVING COUNT(*) > $2 ORDER BY total DESC`
	if sql != want {
		t.Fatalf("sql = %q\nwant %q", sql, want)
	}
	if len(args) != 2 {
		t.Fatalf("args = %#v", args)
	}
}

func TestBuildInsert(t *testing.T) {
	q := newQuery(nil, "users")
	sql, args, err := buildInsert(q, map[string]any{"name": "a", "status": 1}, "")
	if err != nil {
		t.Fatalf("buildInsert: %v", err)
	}
	want := `INSERT INTO "users" ("name", "status") VALUES ($1, $2)`
	if sql != want {
		t.Fatalf("sql = %q\nwant %q", sql, want)
	}
	if len(args) != 2 || args[0] != "a" || args[1] != 1 {
		t.Fatalf("args = %#v", args)
	}
}

func TestBuildInsertGetID(t *testing.T) {
	q := newQuery(nil, "users")
	sql, _, err := buildInsert(q, map[string]any{"name": "a"}, "id")
	if err != nil {
		t.Fatalf("buildInsert: %v", err)
	}
	if !strings.HasSuffix(sql, `RETURNING "id"`) {
		t.Fatalf("sql = %q", sql)
	}
}

func TestBuildInsertMany(t *testing.T) {
	q := newQuery(nil, "users")
	sql, args, err := buildInsertMany(q, []string{"name", "status"}, [][]any{{"a", 1}, {"b", 2}})
	if err != nil {
		t.Fatalf("buildInsertMany: %v", err)
	}
	want := `INSERT INTO "users" ("name", "status") VALUES ($1, $2), ($3, $4)`
	if sql != want {
		t.Fatalf("sql = %q\nwant %q", sql, want)
	}
	if len(args) != 4 {
		t.Fatalf("args = %#v", args)
	}
}

func TestBuildUpdateDeleteGuards(t *testing.T) {
	q := newQuery(nil, "users")
	if _, _, err := buildUpdate(q, map[string]any{"name": "a"}); !errors.Is(err, ErrNoWhere) {
		t.Fatalf("update error = %v, want ErrNoWhere", err)
	}
	if _, _, err := buildDelete(q); !errors.Is(err, ErrNoWhere) {
		t.Fatalf("delete error = %v, want ErrNoWhere", err)
	}

	sql, args, err := buildUpdate(q.WhereEq("id", 1), map[string]any{"name": "a"})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	want := `UPDATE "users" SET "name" = $1 WHERE "id" = $2`
	if sql != want {
		t.Fatalf("sql = %q\nwant %q", sql, want)
	}
	if len(args) != 2 {
		t.Fatalf("args = %#v", args)
	}

	sql, args, err = buildDelete(q.WhereEq("id", 1))
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	want = `DELETE FROM "users" WHERE "id" = $1`
	if sql != want {
		t.Fatalf("sql = %q\nwant %q", sql, want)
	}
	if len(args) != 1 || args[0] != 1 {
		t.Fatalf("args = %#v", args)
	}
}

func TestBuildErrors(t *testing.T) {
	if q := newQuery(nil, "users;drop"); q.Err() == nil {
		t.Fatal("expected invalid table error")
	}
	if q := newQuery(nil, "users").WhereEq("bad name", 1); q.Err() == nil {
		t.Fatal("expected invalid column error")
	}
	if q := newQuery(nil, "users").WhereIn("id"); !errors.Is(q.Err(), ErrEmptyIn) {
		t.Fatalf("empty IN error = %v", q.Err())
	}
	if q := newQuery(nil, "users").OrderBy("id", "SIDEWAYS"); q.Err() == nil {
		t.Fatal("expected invalid direction error")
	}
	if q := newQuery(nil, "users").WhereOp("id", "BETWEEN", 1); q.Err() == nil {
		t.Fatal("expected invalid operator error")
	}
	if q := newQuery(nil, "users").Limit(-1); !errors.Is(q.Err(), ErrInvalidPagination) {
		t.Fatalf("limit error = %v", q.Err())
	}
	if q := newQuery(nil, "users").Select("users.*"); q.Err() != nil {
		t.Fatalf("table star should be valid: %v", q.Err())
	}
}

func TestBuildCount(t *testing.T) {
	q := newQuery(nil, "users").WhereEq("status", 1)
	sql, args, err := buildCount(q)
	if err != nil {
		t.Fatal(err)
	}
	want := `SELECT COUNT(*) FROM "users" WHERE "status" = $1`
	if sql != want {
		t.Fatalf("sql = %q\nwant %q", sql, want)
	}
	if len(args) != 1 {
		t.Fatalf("args = %#v", args)
	}

	q = newQuery(nil, "users").GroupBy("status").Having(raw.SQL("COUNT(*) > ?", 1))
	sql, _, err = buildCount(q)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, `SELECT COUNT(*) FROM (SELECT 1 FROM "users"`) || !strings.Contains(sql, `AS "modra_count"`) {
		t.Fatalf("sql = %q", sql)
	}
}

func TestBuildExists(t *testing.T) {
	q := newQuery(nil, "users").WhereEq("id", 1)
	sql, args, err := buildExists(q)
	if err != nil {
		t.Fatal(err)
	}
	want := `SELECT EXISTS(SELECT 1 FROM "users" WHERE "id" = $1 LIMIT 1)`
	if sql != want {
		t.Fatalf("sql = %q\nwant %q", sql, want)
	}
	if len(args) != 1 {
		t.Fatalf("args = %#v", args)
	}
}

func TestRebind(t *testing.T) {
	sql, args, err := rebind(`a = ? AND b = '?' AND c = ?`, []any{1, 2}, 0)
	if err != nil {
		t.Fatalf("rebind: %v", err)
	}
	want := `a = $1 AND b = '?' AND c = $2`
	if sql != want {
		t.Fatalf("sql = %q\nwant %q", sql, want)
	}
	if len(args) != 2 {
		t.Fatalf("args = %#v", args)
	}

	if _, _, err := rebind(`a = ?`, []any{1, 2}, 0); err == nil {
		t.Fatal("expected argument count error")
	}
	if _, _, err := rebind(`a = 'unterminated`, nil, 0); err == nil {
		t.Fatal("expected unterminated string error")
	}
}

func TestValues(t *testing.T) {
	got := Values([]string{"a", "b"})
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("Values = %#v", got)
	}
	if got := Values(nil); got != nil {
		t.Fatalf("Values(nil) = %#v", got)
	}
	if got := Values(42); len(got) != 1 || got[0] != 42 {
		t.Fatalf("Values(42) = %#v", got)
	}
}
