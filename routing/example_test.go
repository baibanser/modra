package routing_test

import (
	"fmt"
	"net/http"

	"github.com/modra-framework/modra/routing"
	"github.com/modra-framework/modra/web"
)

func ExampleNew() {
	router := routing.New()
	router.Get("/", func(c *web.Context) error {
		return c.String(http.StatusOK, "ok")
	}).Name("home")
	router.Freeze()
	route := router.Routes()[0]
	fmt.Println(route.Method, route.Path, route.Name)
	// Output: GET / home
}
