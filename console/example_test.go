package console_test

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/modra-framework/modra/console"
)

func ExampleRun() {
	cmd := console.Command{
		Name:        "greet",
		Description: "print a greeting",
		Arguments:   []console.Argument{{Name: "name", Required: true}},
		Options:     []console.Option{{Name: "shout", Kind: console.OptionBool}},
		Run: func(ctx context.Context, inv *console.Invocation) error {
			text := "hello " + inv.Arg("name")
			if inv.Bool("shout") {
				text = strings.ToUpper(text)
			}
			_, err := fmt.Fprintln(inv.Out(), text)
			return err
		},
	}

	_ = console.Run(context.Background(), cmd, []string{"--shout", "modra"}, os.Stdout)
	// Output: HELLO MODRA
}
