package module_test

import (
	"fmt"

	"github.com/modra-framework/modra/module"
)

func ExampleNew() {
	m := module.New("admin", module.Prefix("/admin"))
	fmt.Println(m.Name(), m.Prefix(), m.Validate() == nil)
	// Output: admin /admin true
}
