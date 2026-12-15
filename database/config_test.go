package database

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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

type stubQueryTracer struct{}

func (stubQueryTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return ctx
}

func (stubQueryTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestApplyPoolConfigWiresQueryTracer(t *testing.T) {
	poolCfg, err := pgxpool.ParseConfig("postgres://localhost:5432/db?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	tracer := &stubQueryTracer{}
	cfg := Config{
		QueryTracer:    tracer,
		ConnectTimeout: 3 * time.Second,
	}.withDefaults()
	applyPoolConfig(poolCfg, cfg)
	if poolCfg.ConnConfig.Tracer != tracer {
		t.Fatalf("ConnConfig.Tracer = %T, want configured tracer", poolCfg.ConnConfig.Tracer)
	}
	if poolCfg.ConnConfig.ConnectTimeout != 3*time.Second {
		t.Fatalf("ConnectTimeout = %v, want 3s", poolCfg.ConnConfig.ConnectTimeout)
	}
}
