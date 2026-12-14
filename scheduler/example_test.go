package scheduler_test

import (
	"fmt"
	"time"

	"github.com/modra-framework/modra/scheduler"
)

func ExampleNext() {
	from := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	next, err := scheduler.Next("*/15 * * * *", from)
	fmt.Println(next.Format(time.RFC3339), err)
	// Output: 2026-01-01T10:15:00Z <nil>
}
