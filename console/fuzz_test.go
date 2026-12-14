package console

import (
	"context"
	"io"
	"testing"
)

func FuzzRunArgs(f *testing.F) {
	f.Add("target", "--out=/tmp/x")
	f.Add("--json=true", "value")
	f.Add("--", "--not-an-option")
	f.Add("--help", "")
	cmd := Command{
		Name: "demo",
		Arguments: []Argument{
			{Name: "target"},
		},
		Options: []Option{
			{Name: "out", Kind: OptionString},
			{Name: "json", Kind: OptionBool},
		},
		Run: func(context.Context, *Invocation) error { return nil },
	}
	f.Fuzz(func(t *testing.T, first, second string) {
		_ = Run(context.Background(), cmd, []string{first, second}, io.Discard)
	})
}
