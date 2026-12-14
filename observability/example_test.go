package observability_test

import (
	"fmt"

	"github.com/modra-framework/modra/observability"
)

func ExampleNew() {
	telemetry := observability.New()
	fmt.Println(telemetry != nil, telemetry.TraceID(nil) == "")
	// Output: true true
}
