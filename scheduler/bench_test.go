package scheduler_test

import (
	"testing"
	"time"

	"github.com/modra-framework/modra/scheduler"
)

func BenchmarkNext(b *testing.B) {
	from := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := scheduler.Next("*/15 * * * *", from); err != nil {
			b.Fatal(err)
		}
	}
}

func FuzzNext(f *testing.F) {
	f.Add("* * * * *")
	f.Add("*/15 9-17 * * 1-5")
	f.Add("0 0 29 2 *")
	f.Add("")
	from := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, spec string) {
		_, _ = scheduler.Next(spec, from)
	})
}
