package database

import (
	"context"
	"strings"
	"testing"
)

func TestOpenInvalidDSNDoesNotLeakCredentials(t *testing.T) {
	_, err := Open(context.Background(), Config{
		DSN:      "postgres://user:super-secret-password@bad host/db",
		MaxConns: 1,
	})
	if err == nil {
		t.Fatal("invalid DSN succeeded")
	}
	if strings.Contains(err.Error(), "super-secret-password") {
		t.Fatalf("error leaked credentials: %v", err)
	}
}
