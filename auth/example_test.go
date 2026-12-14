package auth_test

import (
	"fmt"

	"github.com/modra-framework/modra/auth"
)

func ExamplePasswordHasher() {
	hasher, _ := auth.NewPasswordHasher(4)
	hash, _ := hasher.Hash("secret")
	ok, _ := hasher.Verify(hash, "secret")
	fmt.Println(ok)
	// Output: true
}
