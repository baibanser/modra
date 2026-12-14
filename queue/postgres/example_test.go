package postgres_test

import (
	"fmt"

	"github.com/modra-framework/modra/queue/postgres"
)

func ExampleMigrations() {
	migrations := postgres.Migrations()
	fmt.Println(len(migrations), migrations[0].Name)
	// Output: 1 001_create_modra_jobs
}
