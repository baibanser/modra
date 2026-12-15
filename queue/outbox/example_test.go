package outbox_test

import (
	"fmt"

	"github.com/baibanser/modra/queue/outbox"
)

func ExampleMigrations() {
	migrations := outbox.Migrations()
	fmt.Println(len(migrations), migrations[0].Name)
	// Output: 2 001_create_modra_outbox
}
