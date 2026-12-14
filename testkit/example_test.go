package testkit_test

import (
	"fmt"

	"github.com/modra-framework/modra/testkit"
)

func ExampleWithAppOptions() {
	opt := testkit.WithAppOptions()
	fmt.Println(opt != nil)
	// Output: true
}
