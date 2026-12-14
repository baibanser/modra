package web_test

import (
	"fmt"
	"net/http"

	"github.com/modra-framework/modra/web"
)

func ExampleErrorf() {
	err := web.Errorf(http.StatusNotFound, "not_found", "post %d missing", 7)
	fmt.Println(err.Status, err.Code, err.Message)
	// Output: 404 not_found post 7 missing
}
