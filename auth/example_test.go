package auth_test

import (
	"context"
	"fmt"

	"github.com/baibanser/modra/auth"
)

func ExamplePasswordHasher() {
	hasher, _ := auth.NewPasswordHasher(4)
	hash, _ := hasher.Hash("secret")
	ok, _ := hasher.Verify(hash, "secret")
	fmt.Println(ok)
	// Output: true
}

func ExampleWithUserLoader() {
	ctx := context.Background()
	sess := newFakeSession()
	c := contextWithSession(sess)
	guard := auth.NewSessionGuard(auth.WithUserLoader(func(_ context.Context, id string) (*auth.User, error) {
		return &auth.User{ID: id, Roles: []string{"member"}}, nil
	}))
	_ = guard.Login(ctx, c, &auth.User{ID: "u1", Roles: []string{"admin"}})
	user, _ := guard.Authenticate(ctx, c)
	fmt.Println(user.ID, user.Roles[0])
	// Output: u1 member
}
