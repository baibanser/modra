package auth_test

import (
	"strings"
	"testing"

	"github.com/modra-framework/modra/auth"
)

func TestPasswordHasher(t *testing.T) {
	hasher, err := auth.NewPasswordHasher(4)
	if err != nil {
		t.Fatalf("NewPasswordHasher: %v", err)
	}
	hash, err := hasher.Hash("correct horse battery staple")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if hash == "" || hash == "correct horse battery staple" || !strings.HasPrefix(hash, "$2") {
		t.Fatalf("unexpected hash %q", hash)
	}
	ok, err := hasher.Verify(hash, "correct horse battery staple")
	if err != nil || !ok {
		t.Fatalf("Verify correct = %v, %v", ok, err)
	}
	ok, err = hasher.Verify(hash, "wrong password")
	if err != nil || ok {
		t.Fatalf("Verify wrong = %v, %v", ok, err)
	}
	if ok, err := hasher.Verify("not-a-bcrypt-hash", "x"); err == nil || ok {
		t.Fatalf("Verify malformed = %v, %v", ok, err)
	}
	if _, err := hasher.Hash(strings.Repeat("a", 73)); err == nil {
		t.Fatal("Hash accepted a password longer than 72 bytes")
	}

	defaultHasher, err := auth.NewPasswordHasher(0)
	if err != nil {
		t.Fatalf("default hasher: %v", err)
	}
	hash2, err := defaultHasher.Hash("secret")
	if err != nil {
		t.Fatalf("default Hash: %v", err)
	}
	if ok, err := defaultHasher.Verify(hash2, "secret"); err != nil || !ok {
		t.Fatalf("default Verify = %v, %v", ok, err)
	}

	for _, cost := range []int{-1, 100} {
		if _, err := auth.NewPasswordHasher(cost); err == nil {
			t.Fatalf("NewPasswordHasher(%d) succeeded", cost)
		}
	}
	var nilHasher *auth.PasswordHasher
	if _, err := nilHasher.Hash("x"); err == nil {
		t.Fatal("nil hasher Hash succeeded")
	}
	if _, err := nilHasher.Verify("x", "y"); err == nil {
		t.Fatal("nil hasher Verify succeeded")
	}

	hash3, err := auth.HashPassword("package-level")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if ok, err := auth.VerifyPassword(hash3, "package-level"); err != nil || !ok {
		t.Fatalf("VerifyPassword = %v, %v", ok, err)
	}
}
