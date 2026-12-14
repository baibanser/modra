package config_test

import (
	"fmt"

	"github.com/baibanser/modra/config"
)

func ExampleNew() {
	view := config.New(map[string]any{
		"app": map[string]any{"name": "modra"},
	})
	name, ok := view.Sub("app").Get("name")
	fmt.Println(name, ok)
	// Output: modra true
}
