package orm_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baibanser/modra/database"
	"github.com/baibanser/modra/orm"
	"github.com/baibanser/modra/testkit"
)

type testUser struct {
	ID      int64        `db:"id"`
	Name    string       `db:"name"`
	Posts   []testPost   `db:"-" orm:"hasMany;table=test_posts;foreignKey=user_id;localKey=id"`
	Profile *testProfile `db:"-" orm:"hasOne;table=test_profiles;foreignKey=user_id;localKey=id"`
}

func (*testUser) TableName() string { return "test_users" }

type testProfile struct {
	ID     int64  `db:"id"`
	UserID int64  `db:"user_id"`
	Bio    string `db:"bio"`
}

func (*testProfile) TableName() string { return "test_profiles" }

type testPost struct {
	ID        int64      `db:"id"`
	UserID    int64      `db:"user_id"`
	Title     string     `db:"title"`
	Body      string     `db:"body"`
	CreatedAt time.Time  `db:"created_at" orm:"createdAt"`
	UpdatedAt time.Time  `db:"updated_at" orm:"updatedAt"`
	DeletedAt *time.Time `db:"deleted_at" orm:"deletedAt"`
	User      *testUser  `db:"-" orm:"belongsTo;table=test_users;foreignKey=user_id;ownerKey=id"`
}

func (*testPost) TableName() string { return "test_posts" }

type testDoc struct {
	ID    string `db:"id" orm:"primaryKey"`
	Title string `db:"title"`
}

func (*testDoc) TableName() string { return "test_docs" }

type hookModel struct {
	ID        int64     `db:"id"`
	Title     string    `db:"title"`
	Calls     *[]string `db:"-"`
	Fail      bool      `db:"-"`
	FailAfter bool      `db:"-"`
}

func (*hookModel) TableName() string { return "test_hooks" }

func (h *hookModel) BeforeCreate(context.Context) error {
	h.record("beforeCreate")
	if h.Fail {
		return errors.New("hook: create rejected")
	}
	return nil
}

func (h *hookModel) AfterCreate(context.Context) error {
	h.record("afterCreate")
	if h.FailAfter {
		return errors.New("hook: after create failed")
	}
	return nil
}
func (h *hookModel) BeforeUpdate(context.Context) error { h.record("beforeUpdate"); return nil }
func (h *hookModel) AfterUpdate(context.Context) error  { h.record("afterUpdate"); return nil }
func (h *hookModel) BeforeDelete(context.Context) error { h.record("beforeDelete"); return nil }
func (h *hookModel) AfterDelete(context.Context) error  { h.record("afterDelete"); return nil }

func (h *hookModel) record(call string) {
	if h.Calls != nil {
		*h.Calls = append(*h.Calls, call)
	}
}

type deleteHookModel struct {
	ID    int64  `db:"id"`
	Title string `db:"title"`
}

var deleteHookCalls []string

func (*deleteHookModel) TableName() string { return "test_delete_hooks" }

func (*deleteHookModel) BeforeDelete(context.Context) error {
	deleteHookCalls = append(deleteHookCalls, "beforeDelete")
	return nil
}

func (*deleteHookModel) AfterDelete(context.Context) error {
	deleteHookCalls = append(deleteHookCalls, "afterDelete")
	return nil
}

func setupORM(t *testing.T) *database.DB {
	t.Helper()
	db := testkit.NewDB(t)
	ctx := context.Background()
	stmts := []string{
		`create table test_users (id bigserial primary key, name text not null)`,
		`create table test_profiles (id bigserial primary key, user_id bigint not null unique, bio text not null)`,
		`create table test_posts (
			id bigserial primary key,
			user_id bigint not null,
			title text not null,
			body text not null default '',
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now(),
			deleted_at timestamptz
		)`,
		`create table test_docs (id uuid primary key default gen_random_uuid(), title text not null)`,
		`create table test_hooks (id bigserial primary key, title text not null)`,
		`create table test_delete_hooks (id bigserial primary key, title text not null)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			t.Fatalf("exec %q: %v", stmt, err)
		}
	}
	return db
}

func newUser(t *testing.T, db *database.DB, name string) int64 {
	t.Helper()
	id, err := db.Table("test_users").InsertGetID(context.Background(), map[string]any{"name": name})
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

func TestModelCRUDAndSoftDelete(t *testing.T) {
	db := setupORM(t)
	ctx := context.Background()
	posts := orm.NewModel[testPost](db)
	userID := newUser(t, db, "alice")

	post := &testPost{UserID: userID, Title: "first", Body: "hello"}
	if err := posts.Create(ctx, post); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if post.ID == 0 {
		t.Fatal("Create did not backfill the primary key")
	}
	if post.CreatedAt.IsZero() || post.UpdatedAt.IsZero() {
		t.Fatalf("timestamps not set: %#v", post)
	}
	createdAt := post.CreatedAt

	found, err := posts.Query().FindByID(ctx, post.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if found.Title != "first" || found.UserID != userID {
		t.Fatalf("found = %#v", found)
	}

	time.Sleep(time.Millisecond)
	post.Title = "updated"
	if err := posts.Save(ctx, post); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !post.CreatedAt.Equal(createdAt) {
		t.Fatalf("Save overwrote createdAt: %v -> %v", createdAt, post.CreatedAt)
	}
	if !post.UpdatedAt.After(createdAt) {
		t.Fatalf("Save did not advance updatedAt: %v", post.UpdatedAt)
	}

	updated, err := posts.Query().FindByID(ctx, post.ID)
	if err != nil {
		t.Fatalf("FindByID after Save: %v", err)
	}
	if updated.Title != "updated" {
		t.Fatalf("title = %q", updated.Title)
	}

	beforeDelete := post.UpdatedAt
	time.Sleep(time.Millisecond)
	if err := posts.Delete(ctx, post.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := posts.Query().FindByID(ctx, post.ID); !errors.Is(err, database.ErrNoRows) {
		t.Fatalf("soft-deleted FindByID err = %v, want ErrNoRows", err)
	}
	post.Title = "resurrect"
	if err := posts.Save(ctx, post); !errors.Is(err, database.ErrNoRows) {
		t.Fatalf("Save soft-deleted row err = %v, want ErrNoRows", err)
	}
	if n, err := posts.Query().Count(ctx); err != nil || n != 0 {
		t.Fatalf("Count = %d, %v", n, err)
	}
	if ok, err := posts.Query().Exists(ctx); err != nil || ok {
		t.Fatalf("Exists = %v, %v", ok, err)
	}

	all, err := posts.Query().Unscoped().Get(ctx)
	if err != nil {
		t.Fatalf("Unscoped Get: %v", err)
	}
	if len(all) != 1 || all[0].DeletedAt == nil {
		t.Fatalf("unscoped rows = %#v", all)
	}
	trashed, err := posts.Query().WithTrashed().FindByID(ctx, post.ID)
	if err != nil {
		t.Fatalf("WithTrashed FindByID: %v", err)
	}
	if trashed.DeletedAt == nil {
		t.Fatal("WithTrashed did not return deleted_at")
	}
	if !trashed.UpdatedAt.After(beforeDelete) {
		t.Fatalf("soft delete did not advance updated_at: %v <= %v", trashed.UpdatedAt, beforeDelete)
	}

	if err := posts.Delete(ctx, post.ID); !errors.Is(err, database.ErrNoRows) {
		t.Fatalf("second Delete err = %v, want ErrNoRows", err)
	}
	if err := posts.Save(ctx, &testPost{ID: 999999, Title: "gone", UserID: userID}); !errors.Is(err, database.ErrNoRows) {
		t.Fatalf("Save missing row err = %v, want ErrNoRows", err)
	}
	if err := posts.Save(ctx, &testPost{Title: "no id"}); !errors.Is(err, orm.ErrMissingPrimaryKey) {
		t.Fatalf("Save zero pk err = %v, want ErrMissingPrimaryKey", err)
	}
}

func TestModelPaginationAndEmptyResults(t *testing.T) {
	db := setupORM(t)
	ctx := context.Background()
	posts := orm.NewModel[testPost](db)
	userID := newUser(t, db, "alice")

	for _, title := range []string{"a", "b", "c"} {
		if err := posts.Create(ctx, &testPost{UserID: userID, Title: title}); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}

	page, err := posts.Query().OrderBy("id", database.Asc).Paginate(ctx, 2, 2)
	if err != nil {
		t.Fatalf("Paginate: %v", err)
	}
	if page.Total != 3 || page.Pages != 2 || page.Page != 2 || len(page.Items) != 1 || page.Items[0].Title != "c" {
		t.Fatalf("page = %#v", page)
	}

	empty, err := posts.Query().WhereEq("title", "missing").Get(ctx)
	if err != nil {
		t.Fatalf("Get empty: %v", err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatalf("empty = %#v, want non-nil empty slice", empty)
	}
	if _, err := posts.Query().WhereEq("title", "missing").First(ctx); !errors.Is(err, database.ErrNoRows) {
		t.Fatalf("First err = %v, want ErrNoRows", err)
	}
}

func TestModelCustomPrimaryKey(t *testing.T) {
	db := setupORM(t)
	ctx := context.Background()
	docs := orm.NewModel[testDoc](db)

	doc := &testDoc{Title: "generated"}
	if err := docs.Create(ctx, doc); err != nil {
		t.Fatalf("Create generated pk: %v", err)
	}
	if doc.ID == "" {
		t.Fatal("Create did not backfill the string primary key")
	}
	found, err := docs.Query().FindByID(ctx, doc.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if found.Title != "generated" {
		t.Fatalf("found = %#v", found)
	}

	explicit := &testDoc{ID: "00000000-0000-0000-0000-000000000001", Title: "explicit"}
	if err := docs.Create(ctx, explicit); err != nil {
		t.Fatalf("Create explicit pk: %v", err)
	}
	if explicit.ID != "00000000-0000-0000-0000-000000000001" {
		t.Fatalf("explicit id = %q", explicit.ID)
	}

	if err := docs.Delete(ctx, explicit.ID); err != nil {
		t.Fatalf("hard Delete: %v", err)
	}
	if _, err := docs.Query().FindByID(ctx, explicit.ID); !errors.Is(err, database.ErrNoRows) {
		t.Fatalf("FindByID after delete err = %v, want ErrNoRows", err)
	}
}

func TestSoftDeleteFilterWithOrConditions(t *testing.T) {
	db := setupORM(t)
	ctx := context.Background()
	posts := orm.NewModel[testPost](db)
	userID := newUser(t, db, "alice")

	active := &testPost{UserID: userID, Title: "active"}
	if err := posts.Create(ctx, active); err != nil {
		t.Fatal(err)
	}
	deleted := &testPost{UserID: userID, Title: "deleted"}
	if err := posts.Create(ctx, deleted); err != nil {
		t.Fatal(err)
	}
	if err := posts.Delete(ctx, deleted.ID); err != nil {
		t.Fatal(err)
	}

	got, err := posts.Query().
		WhereEq("id", deleted.ID).
		OrWhereEq("id", active.ID).
		Get(ctx)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(got) != 1 || got[0].ID != active.ID {
		t.Fatalf("got = %#v, want only active post", got)
	}
}

func TestModelHooks(t *testing.T) {
	db := setupORM(t)
	ctx := context.Background()
	models := orm.NewModel[hookModel](db)

	var calls []string
	v := &hookModel{Title: "hooked", Calls: &calls}
	if err := models.Create(ctx, v); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := models.Save(ctx, v); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := models.DeleteModel(ctx, v); err != nil {
		t.Fatalf("DeleteModel: %v", err)
	}
	want := []string{"beforeCreate", "afterCreate", "beforeUpdate", "afterUpdate", "beforeDelete", "afterDelete"}
	if len(calls) != len(want) {
		t.Fatalf("calls = %#v", calls)
	}
	for i, call := range want {
		if calls[i] != call {
			t.Fatalf("calls = %#v, want %#v", calls, want)
		}
	}

	var rejected []string
	failing := &hookModel{Title: "rejected", Calls: &rejected, Fail: true}
	if err := models.Create(ctx, failing); err == nil {
		t.Fatal("Create with failing hook succeeded")
	}
	var afterFailCalls []string
	afterFail := &hookModel{Title: "after-fail", Calls: &afterFailCalls, FailAfter: true}
	if err := models.Create(ctx, afterFail); err == nil || !strings.Contains(err.Error(), "after create failed") {
		t.Fatalf("Create with failing AfterCreate err = %v", err)
	}
	if n, err := models.Query().WhereEq("title", "after-fail").Count(ctx); err != nil || n != 0 {
		t.Fatalf("rolled back hook row count = %d, %v", n, err)
	}
}

func TestDeleteByIDRunsHooks(t *testing.T) {
	db := setupORM(t)
	ctx := context.Background()
	models := orm.NewModel[deleteHookModel](db)
	v := &deleteHookModel{Title: "with-hooks"}
	if err := models.Create(ctx, v); err != nil {
		t.Fatal(err)
	}
	deleteHookCalls = nil
	if err := models.Delete(ctx, v.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	want := []string{"beforeDelete", "afterDelete"}
	if len(deleteHookCalls) != len(want) || deleteHookCalls[0] != want[0] || deleteHookCalls[1] != want[1] {
		t.Fatalf("delete hooks = %#v, want %#v", deleteHookCalls, want)
	}
	if _, err := models.Query().FindByID(ctx, v.ID); !errors.Is(err, database.ErrNoRows) {
		t.Fatalf("FindByID after delete = %v, want ErrNoRows", err)
	}
	if n, err := models.Query().Count(ctx); err != nil || n != 0 {
		t.Fatalf("Count = %d, %v; want 0", n, err)
	}
}

func TestModelRelations(t *testing.T) {
	db := setupORM(t)
	ctx := context.Background()
	posts := orm.NewModel[testPost](db)
	users := orm.NewModel[testUser](db)

	alice := newUser(t, db, "alice")
	bob := newUser(t, db, "bob")
	if _, err := db.Table("test_profiles").Insert(ctx, map[string]any{"user_id": alice, "bio": "hi"}); err != nil {
		t.Fatalf("insert profile: %v", err)
	}

	first := &testPost{UserID: alice, Title: "a1"}
	second := &testPost{UserID: alice, Title: "a2"}
	third := &testPost{UserID: bob, Title: "b1"}
	for _, p := range []*testPost{first, second, third} {
		if err := posts.Create(ctx, p); err != nil {
			t.Fatalf("Create post: %v", err)
		}
	}

	got, err := users.Query().With("Posts").With("Profile").OrderBy("id", database.Asc).Get(ctx)
	if err != nil {
		t.Fatalf("Get users: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("users = %#v", got)
	}
	if len(got[0].Posts) != 2 || got[0].Posts[0].Title != "a1" || got[0].Posts[1].Title != "a2" {
		t.Fatalf("alice posts = %#v", got[0].Posts)
	}
	if got[0].Profile == nil || got[0].Profile.Bio != "hi" {
		t.Fatalf("alice profile = %#v", got[0].Profile)
	}
	if got[1].Posts == nil || len(got[1].Posts) != 1 || got[1].Posts[0].Title != "b1" {
		t.Fatalf("bob posts = %#v", got[1].Posts)
	}
	if got[1].Profile != nil {
		t.Fatalf("bob profile = %#v", got[1].Profile)
	}

	loaded, err := posts.Query().With("User").WhereEq("user_id", alice).OrderBy("id", database.Asc).Get(ctx)
	if err != nil {
		t.Fatalf("Get posts: %v", err)
	}
	if len(loaded) != 2 || loaded[0].User == nil || loaded[0].User.ID != alice {
		t.Fatalf("posts with user = %#v", loaded)
	}

	one, err := posts.Query().With("User").FindByID(ctx, third.ID)
	if err != nil {
		t.Fatalf("FindByID with relation: %v", err)
	}
	if one.User == nil || one.User.Name != "bob" {
		t.Fatalf("belongsTo = %#v", one.User)
	}
	list, err := users.Query().With("Posts").OrderBy("id", database.Asc).First(ctx)
	if err != nil {
		t.Fatalf("First with relation: %v", err)
	}
	if list.ID != alice || len(list.Posts) != 2 {
		t.Fatalf("First = %#v", list)
	}
	page, err := users.Query().With("Posts").OrderBy("id", database.Asc).Paginate(ctx, 1, 2)
	if err != nil {
		t.Fatalf("Paginate with relation: %v", err)
	}
	if len(page.Items) != 2 || len(page.Items[0].Posts) != 2 {
		t.Fatalf("page = %#v", page)
	}

	if err := posts.Delete(ctx, first.ID); err != nil {
		t.Fatalf("delete post: %v", err)
	}
	after, err := users.Query().With("Posts").WhereEq("id", alice).First(ctx)
	if err != nil {
		t.Fatalf("First after delete: %v", err)
	}
	if len(after.Posts) != 1 || after.Posts[0].ID != second.ID {
		t.Fatalf("preload leaked soft-deleted rows: %#v", after.Posts)
	}
	trashed, err := users.Query().Unscoped().With("Posts").WhereEq("id", alice).First(ctx)
	if err != nil {
		t.Fatalf("Unscoped preload: %v", err)
	}
	if len(trashed.Posts) != 2 {
		t.Fatalf("Unscoped preload = %#v, want deleted child included", trashed.Posts)
	}
}

func TestModelWithTx(t *testing.T) {
	db := setupORM(t)
	ctx := context.Background()
	posts := orm.NewModel[testPost](db)
	userID := newUser(t, db, "alice")

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	txPosts := posts.WithTx(tx)
	inTx := &testPost{UserID: userID, Title: "uncommitted"}
	if err := txPosts.Create(ctx, inTx); err != nil {
		t.Fatalf("Create in tx: %v", err)
	}
	if n, err := txPosts.Query().Count(ctx); err != nil || n != 1 {
		t.Fatalf("tx Count = %d, %v", n, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if n, err := posts.Query().Count(ctx); err != nil || n != 0 {
		t.Fatalf("Count after rollback = %d, %v", n, err)
	}

	tx, err = db.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	committed := &testPost{UserID: userID, Title: "committed"}
	if err := posts.WithTx(tx).Create(ctx, committed); err != nil {
		t.Fatalf("Create in tx: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if _, err := posts.Query().FindByID(ctx, committed.ID); err != nil {
		t.Fatalf("FindByID after commit: %v", err)
	}

	if err := posts.WithTx(nil).Err(); !errors.Is(err, orm.ErrInvalidModel) {
		t.Fatalf("WithTx(nil) err = %v", err)
	}
}

func TestModelErrors(t *testing.T) {
	db := setupORM(t)
	ctx := context.Background()

	if err := orm.NewModel[testPost](nil).Err(); !errors.Is(err, orm.ErrInvalidModel) {
		t.Fatalf("NewModel(nil) err = %v", err)
	}

	posts := orm.NewModel[testPost](db)
	if _, err := posts.Query().With("Nope").Get(ctx); !errors.Is(err, orm.ErrUnknownRelation) {
		t.Fatalf("unknown relation err = %v", err)
	}
	if err := posts.Delete(ctx, nil); !errors.Is(err, orm.ErrMissingPrimaryKey) {
		t.Fatalf("Delete(nil) err = %v", err)
	}
	if err := posts.Create(ctx, nil); !errors.Is(err, orm.ErrInvalidModel) {
		t.Fatalf("Create(nil) err = %v", err)
	}

	bad := orm.NewModel[int](db)
	if !errors.Is(bad.Err(), orm.ErrInvalidModel) {
		t.Fatalf("NewModel[int] err = %v", bad.Err())
	}
	if _, err := bad.Query().Get(ctx); !errors.Is(err, orm.ErrInvalidModel) {
		t.Fatalf("bad Get err = %v", err)
	}
	if _, err := bad.Query().FindByID(ctx, 1); !errors.Is(err, orm.ErrInvalidModel) {
		t.Fatalf("bad FindByID err = %v", err)
	}
	if err := bad.Create(ctx, new(int)); !errors.Is(err, orm.ErrInvalidModel) {
		t.Fatalf("bad Create err = %v", err)
	}
}
