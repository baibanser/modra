package database_test

import (
	"fmt"

	"github.com/modra-framework/modra/database"
)

func ExampleValues() {
	values := database.Values([]int{1, 2, 3})
	fmt.Println(len(values), values[0], values[2])
	// Output: 3 1 3
}
