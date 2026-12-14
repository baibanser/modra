package view_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/modra-framework/modra/view"
)

func ExampleEngine_Render() {
	root, err := os.MkdirTemp("", "modra-view-example")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(root)
	layout := filepath.Join(root, "layouts", "app.html")
	page := filepath.Join(root, "home.html")
	if err := os.MkdirAll(filepath.Dir(layout), 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(layout, []byte(`{{define "layout"}}<html><body>{{template "content" .}}</body></html>{{end}}`), 0o644); err != nil {
		panic(err)
	}
	if err := os.WriteFile(page, []byte(`{{define "content"}}<h1>{{.Title}}</h1>{{end}}`), 0o644); err != nil {
		panic(err)
	}

	engine, err := view.New(root)
	if err != nil {
		panic(err)
	}
	out, err := engine.Render(context.Background(), "home", view.Data{"Title": "Modra"})
	fmt.Println(string(out), err)
	// Output: <html><body><h1>Modra</h1></body></html> <nil>
}
