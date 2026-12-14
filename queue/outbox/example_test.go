package outbox_test

import (
	"fmt"

	"github.com/modra-framework/modra/queue/outbox"
)

func ExampleMigrations() {
	migrations := outbox.Migrations()
	fmt.Println(len(migrations), migrations[0].Name)
	// Output: 1 001_create_modra_outbox
}
