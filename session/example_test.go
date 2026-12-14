package session_test

import (
	"fmt"

	"github.com/modra-framework/modra/session"
)

func ExampleNew() {
	mgr, err := session.New(session.Config{
		Key: []byte("0123456789abcdef0123456789abcdef"),
	})
	fmt.Println(mgr != nil, err)
	// Output: true <nil>
}
