package orm_test

import (
	"context"
	"os"

	"github.com/modra-framework/modra/database"
	"github.com/modra-framework/modra/orm"
)

type examplePost struct {
	ID        int64  `db:"id"`
	Title     string `db:"title"`
	Published bool   `db:"published"`
}

func (*examplePost) TableName() string { return "posts" }

// ExampleNewModel shows the model/query split. The application opens the
// database; the App registers it and closes it on Shutdown.
func ExampleNewModel() {
	db, err := database.Open(context.Background(), database.Config{DSN: os.Getenv("MODRA_DB_DSN")})
	if err != nil {
		return
	}
	posts := orm.NewModel[examplePost](db)
	_, _ = posts.Query().
		WhereEq("published", true).
		OrderBy("id", database.Desc).
		Limit(10).
		Get(context.Background())
}
