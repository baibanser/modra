package orm

import (
	"context"
	"testing"

	"github.com/modra-framework/modra/database"
	"github.com/modra-framework/modra/testkit"
)

type countUser struct {
	ID    int64       `db:"id"`
	Posts []countPost `db:"-" orm:"hasMany;table=count_posts;foreignKey=user_id;localKey=id"`
}

func (*countUser) TableName() string { return "count_users" }

type countPost struct {
	ID     int64 `db:"id"`
	UserID int64 `db:"user_id"`
}

func (*countPost) TableName() string { return "count_posts" }

type countingQuerier struct {
	db     *database.DB
	tables int
}

func (c *countingQuerier) Table(name string) *database.Query {
	c.tables++
	return c.db.Table(name)
}

func TestPreloadBatchesQueries(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()
	for _, stmt := range []string{
		`create table count_users (id bigserial primary key)`,
		`create table count_posts (id bigserial primary key, user_id bigint not null)`,
	} {
		if _, err := db.Exec(ctx, stmt); err != nil {
			t.Fatalf("exec: %v", err)
		}
	}
	var first, second int64
	if err := db.Pgx().QueryRow(ctx, `insert into count_users default values returning id`).Scan(&first); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := db.Pgx().QueryRow(ctx, `insert into count_users default values returning id`).Scan(&second); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	for _, userID := range []int64{first, first, second} {
		if _, err := db.Table("count_posts").Insert(ctx, map[string]any{"user_id": userID}); err != nil {
			t.Fatalf("insert post: %v", err)
		}
	}

	counter := &countingQuerier{db: db}
	m, err := metaFor[countUser]()
	if err != nil {
		t.Fatalf("metaFor: %v", err)
	}
	users, err := newQuery[countUser](counter, m, nil).With("Posts").OrderBy("id", database.Asc).Get(ctx)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if counter.tables != 2 {
		t.Fatalf("issued %d queries, want 2 (parents + one batched preload)", counter.tables)
	}
	if len(users) != 2 || len(users[0].Posts) != 2 || len(users[1].Posts) != 1 {
		t.Fatalf("users = %#v", users)
	}
}
