package orm

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

type MetaBase struct {
	ID        int64     `db:"id"`
	CreatedAt time.Time `db:"created_at" orm:"createdAt"`
}

type metaArticle struct {
	MetaBase
	Title    string `db:"title"`
	Internal string `db:"-"`
}

func (m *metaArticle) TableName() string { return "articles" }

type metaValueTable struct {
	ID int64 `db:"id"`
}

func (metaValueTable) TableName() string { return "value_tables" }

type metaCustomPK struct {
	Key   string `db:"key" orm:"primaryKey"`
	Title string
}

type metaNoPK struct {
	Name string `db:"name"`
}

type metaBadRelation struct {
	ID    int64 `db:"id"`
	Posts []int `db:"-" orm:"hasMany;table=posts;foreignKey=user_id"`
}

type metaUnknownRelation struct {
	ID    int64 `db:"id"`
	Posts []int `db:"-" orm:"belongsToMany;table=posts"`
}

type metaMissingLocal struct {
	ID   int64      `db:"id"`
	Tags []metaNoPK `db:"-" orm:"hasMany;table=tags;foreignKey=article_id;localKey=missing"`
}

type metaRelChild struct {
	ID        int64  `db:"id"`
	ParentKey string `db:"parent_key"`
}

type metaRelBeforePK struct {
	Children []metaRelChild `db:"-" orm:"hasMany;foreignKey=parent_key"`
	Key      string         `db:"key" orm:"primaryKey"`
}

type metaRelDefaultTable struct {
	ID       int64         `db:"id"`
	Articles []metaArticle `db:"-" orm:"hasMany;foreignKey=id"`
}

func TestSnake(t *testing.T) {
	cases := map[string]string{
		"UserID":     "user_id",
		"URL":        "url",
		"HTTPServer": "http_server",
		"ID":         "id",
		"Title":      "title",
		"Post2ID":    "post2_id",
	}
	for in, want := range cases {
		if got := snake(in); got != want {
			t.Errorf("snake(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseORMTag(t *testing.T) {
	opts := parseORMTag("hasMany;table=posts;foreignKey=user_id;localKey = id")
	if opts["hasMany"] != "true" {
		t.Fatalf("hasMany = %q", opts["hasMany"])
	}
	if opts["table"] != "posts" || opts["foreignKey"] != "user_id" || opts["localKey"] != "id" {
		t.Fatalf("opts = %#v", opts)
	}
}

func TestDeriveMetaTableNameAndColumns(t *testing.T) {
	m, err := metaForType(reflect.TypeOf(metaArticle{}))
	if err != nil {
		t.Fatalf("metaForType: %v", err)
	}
	if m.table != "articles" {
		t.Fatalf("table = %q", m.table)
	}
	if m.primaryKey != "id" {
		t.Fatalf("primaryKey = %q", m.primaryKey)
	}
	want := []string{"id", "created_at", "title"}
	if !reflect.DeepEqual(m.columns, want) {
		t.Fatalf("columns = %#v, want %#v", m.columns, want)
	}
	if len(m.createdAt) == 0 {
		t.Fatal("createdAt path missing")
	}
	if _, ok := m.fields["internal"]; ok {
		t.Fatal("db:\"-\" field must be skipped")
	}
	if got := fieldPath(t, m, "title"); !reflect.DeepEqual(got, []int{1}) {
		t.Fatalf("title path = %#v", got)
	}
}

func TestMetaValueReceiverTableName(t *testing.T) {
	m, err := metaForType(reflect.TypeOf(metaValueTable{}))
	if err != nil {
		t.Fatalf("metaForType: %v", err)
	}
	if m.table != "value_tables" {
		t.Fatalf("table = %q", m.table)
	}
}

func TestMetaCustomPrimaryKey(t *testing.T) {
	m, err := metaForType(reflect.TypeOf(metaCustomPK{}))
	if err != nil {
		t.Fatalf("metaForType: %v", err)
	}
	if m.primaryKey != "key" {
		t.Fatalf("primaryKey = %q", m.primaryKey)
	}
	if !reflect.DeepEqual(m.pkIndex, []int{0}) {
		t.Fatalf("pkIndex = %#v", m.pkIndex)
	}
	if len(m.columns) != 1 || m.columns[0] != "title" {
		t.Fatalf("columns = %#v", m.columns)
	}
}

func TestMetaErrors(t *testing.T) {
	cases := []struct {
		name string
		v    any
	}{
		{"not a struct", 42},
		{"no primary key", metaNoPK{}},
		{"bad relation type", metaBadRelation{}},
		{"unknown relation", metaUnknownRelation{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := metaForType(reflect.TypeOf(tc.v))
			if !errors.Is(err, ErrInvalidModel) {
				t.Fatalf("err = %v, want ErrInvalidModel", err)
			}
		})
	}
}

func TestMetaMissingRelationKey(t *testing.T) {
	_, err := metaForType(reflect.TypeOf(metaMissingLocal{}))
	if !errors.Is(err, ErrInvalidModel) {
		t.Fatalf("err = %v, want ErrInvalidModel", err)
	}
}

func TestMetaRelationDefaults(t *testing.T) {
	m, err := metaForType(reflect.TypeOf(metaRelBeforePK{}))
	if err != nil {
		t.Fatalf("metaForType: %v", err)
	}
	if m.primaryKey != "key" {
		t.Fatalf("primaryKey = %q, want key", m.primaryKey)
	}
	rel := m.relations["Children"]
	if rel == nil || rel.localKey != "key" {
		t.Fatalf("relation default localKey = %#v, want key", rel)
	}

	parent, err := metaForType(reflect.TypeOf(metaRelDefaultTable{}))
	if err != nil {
		t.Fatalf("metaForType default table: %v", err)
	}
	articles := parent.relations["Articles"]
	if articles == nil || articles.table != "articles" {
		t.Fatalf("relation default table = %#v, want articles", articles)
	}
}

func TestMetaPointerReceiverTableName(t *testing.T) {
	m, err := metaForType(reflect.TypeOf(metaArticle{}))
	if err != nil {
		t.Fatalf("metaForType: %v", err)
	}
	if m.table == "" {
		t.Fatal("pointer receiver TableName not honoured")
	}
}

func fieldPath(t *testing.T, m *meta, column string) []int {
	t.Helper()
	path, ok := m.fields[column]
	if !ok {
		t.Fatalf("column %q has no field path", column)
	}
	return path
}
