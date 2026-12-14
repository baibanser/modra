package migration_test

import (
	"fmt"

	"github.com/modra-framework/modra/database/migration"
)

func ExampleSource() {
	source := migration.Source{
		Module: "blog",
		Migrations: []migration.Migration{
			{Name: "001_create_posts"},
		},
	}
	fmt.Println(source.Module, source.Migrations[0].Name)
	// Output: blog 001_create_posts
}
