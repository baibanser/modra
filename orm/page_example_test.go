package orm_test

import (
	"encoding/json"
	"fmt"

	"github.com/modra-framework/modra/orm"
)

func ExamplePage() {
	page := orm.Page[string]{
		Items: []string{"first"},
		Page:  1,
		Size:  10,
		Pages: 1,
		Total: 1,
	}
	data, err := json.Marshal(page)
	fmt.Println(string(data), err)
	// Output: {"items":["first"],"page":1,"size":10,"pages":1,"total":1} <nil>
}
