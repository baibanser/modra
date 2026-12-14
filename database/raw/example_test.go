package raw_test

import (
	"fmt"

	"github.com/modra-framework/modra/database/raw"
)

func ExampleSQL() {
	stmt := raw.SQL("select * from posts where id = ?", 7)
	fmt.Println(stmt.Query, stmt.Args[0])
	// Output: select * from posts where id = ? 7
}
