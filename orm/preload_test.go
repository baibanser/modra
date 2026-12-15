package orm

import (
	"context"
	"testing"

	"github.com/baibanser/modra/database"
	"github.com/baibanser/modra/testkit"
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

type ptrAuthor struct {
	ID    int64     `db:"id"`
	Name  string    `db:"name"`
	Posts []ptrPost `db:"-" orm:"hasMany;foreignKey=author_id"`
}

func (*ptrAuthor) TableName() string { return "ptr_authors" }

type ptrPost struct {
	ID       int64      `db:"id"`
	AuthorID *int64     `db:"author_id"`
	Title    string     `db:"title"`
	Author   *ptrAuthor `db:"-" orm:"belongsTo;foreignKey=author_id"`
}

func (*ptrPost) TableName() string { return "ptr_posts" }

func TestPreloadPointerForeignKeyAndDefaultTable(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()
	for _, stmt := range []string{
		`create table ptr_authors (id bigserial primary key, name text not null)`,
		`create table ptr_posts (id bigserial primary key, author_id bigint not null, title text not null)`,
	} {
		if _, err := db.Exec(ctx, stmt); err != nil {
			t.Fatalf("exec: %v", err)
		}
	}
	var authorID int64
	if err := db.QueryRow(ctx, `insert into ptr_authors (name) values ('alice') returning id`).Scan(&authorID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `insert into ptr_posts (author_id, title) values ($1, 'post')`, authorID); err != nil {
		t.Fatal(err)
	}

	authors, err := NewModel[ptrAuthor](db).Query().With("Posts").Get(ctx)
	if err != nil {
		t.Fatalf("preload posts: %v", err)
	}
	if len(authors) != 1 || len(authors[0].Posts) != 1 || authors[0].Posts[0].Title != "post" {
		t.Fatalf("authors = %#v", authors)
	}

	posts, err := NewModel[ptrPost](db).Query().With("Author").Get(ctx)
	if err != nil {
		t.Fatalf("preload author: %v", err)
	}
	if len(posts) != 1 || posts[0].AuthorID == nil || *posts[0].AuthorID != authorID {
		t.Fatalf("posts = %#v", posts)
	}
	if posts[0].Author == nil || posts[0].Author.ID != authorID || posts[0].Author.Name != "alice" {
		t.Fatalf("post author = %#v", posts[0].Author)
	}
}
