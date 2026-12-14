package observability_test

import (
	"context"
	"fmt"

	"github.com/modra-framework/modra/observability"
)

func ExampleNew() {
	telemetry := observability.New()
	fmt.Println(telemetry != nil, telemetry.TraceID(context.Background()) == "")
	// Output: true true
}
