package auth

import (
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// DefaultBcryptCost is the bcrypt cost used by HashPassword and
// VerifyPassword. Lower values are useful in tests.
const DefaultBcryptCost = 12

// PasswordHasher hashes and verifies passwords with bcrypt.
type PasswordHasher struct {
	cost int
}

// NewPasswordHasher creates a hasher. cost 0 uses DefaultBcryptCost; otherwise
// cost must be within bcrypt.MinCost..bcrypt.MaxCost.
func NewPasswordHasher(cost int) (*PasswordHasher, error) {
	if cost == 0 {
		cost = DefaultBcryptCost
	}
	if cost < bcrypt.MinCost || cost > bcrypt.MaxCost {
		return nil, fmt.Errorf("auth: bcrypt cost %d out of range", cost)
	}
	return &PasswordHasher{cost: cost}, nil
}

// Hash returns a bcrypt hash of password.
func (h *PasswordHasher) Hash(password string) (string, error) {
	if h == nil {
		return "", errors.New("auth: nil password hasher")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), h.cost)
	if err != nil {
		return "", fmt.Errorf("auth: hash password: %w", err)
	}
	return string(hash), nil
}

// Verify reports whether password matches hash. A mismatch returns false, nil;
// malformed hashes return an error.
func (h *PasswordHasher) Verify(hash, password string) (bool, error) {
	if h == nil {
		return false, errors.New("auth: nil password hasher")
	}
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	if err == nil {
		return true, nil
	}
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return false, nil
	}
	return false, fmt.Errorf("auth: verify password: %w", err)
}

var defaultPasswordHasher = &PasswordHasher{cost: DefaultBcryptCost}

// HashPassword hashes password with the default bcrypt cost.
func HashPassword(password string) (string, error) {
	return defaultPasswordHasher.Hash(password)
}

// VerifyPassword verifies password against a bcrypt hash.
func VerifyPassword(hash, password string) (bool, error) {
	return defaultPasswordHasher.Verify(hash, password)
}
