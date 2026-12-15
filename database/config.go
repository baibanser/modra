package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Config configures a PostgreSQL connection pool.
type Config struct {
	DSN             string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
	ConnectTimeout  time.Duration
	ConnectAttempts int
	ConnectBackoff  time.Duration
	SearchPath      string
	// QueryTracer optionally traces Query, QueryRow, and Exec calls (for
	// example observability.PGXTracer()). It is additive and defaults to nil.
	QueryTracer pgx.QueryTracer
}

func applyPoolConfig(poolCfg *pgxpool.Config, cfg Config) {
	poolCfg.MaxConns = cfg.MaxConns
	poolCfg.MinConns = cfg.MinConns
	poolCfg.MaxConnLifetime = cfg.MaxConnLifetime
	poolCfg.MaxConnIdleTime = cfg.MaxConnIdleTime
	poolCfg.ConnConfig.ConnectTimeout = cfg.ConnectTimeout
	if cfg.QueryTracer != nil {
		poolCfg.ConnConfig.Tracer = cfg.QueryTracer
	}
	if cfg.SearchPath != "" {
		if poolCfg.ConnConfig.RuntimeParams == nil {
			poolCfg.ConnConfig.RuntimeParams = make(map[string]string)
		}
		poolCfg.ConnConfig.RuntimeParams["search_path"] = cfg.SearchPath
	}
}

func (c Config) withDefaults() Config {
	if c.MaxConns == 0 {
		c.MaxConns = 10
	}
	if c.MaxConnLifetime == 0 {
		c.MaxConnLifetime = 30 * time.Minute
	}
	if c.MaxConnIdleTime == 0 {
		c.MaxConnIdleTime = 5 * time.Minute
	}
	if c.ConnectTimeout == 0 {
		c.ConnectTimeout = 5 * time.Second
	}
	if c.ConnectAttempts == 0 {
		c.ConnectAttempts = 5
	}
	if c.ConnectBackoff == 0 {
		c.ConnectBackoff = 200 * time.Millisecond
	}
	return c
}

// Open creates a PostgreSQL pool and verifies connectivity with bounded retries.
func Open(ctx context.Context, cfg Config) (*DB, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cfg = cfg.withDefaults()

	if cfg.DSN == "" {
		return nil, fmt.Errorf("database: empty DSN")
	}
	if cfg.MaxConns < 1 {
		return nil, fmt.Errorf("database: MaxConns must be >= 1")
	}
	if cfg.MinConns < 0 || cfg.MinConns > cfg.MaxConns {
		return nil, fmt.Errorf("database: MinConns must be between 0 and MaxConns")
	}
	if cfg.SearchPath != "" && !isSimpleIdent(cfg.SearchPath) {
		return nil, fmt.Errorf("%w: search_path %q", ErrInvalidIdentifier, cfg.SearchPath)
	}

	poolCfg, err := pgxpool.ParseConfig(cfg.DSN)
	if err != nil {
		// The parser error may echo the DSN, including credentials.
		return nil, fmt.Errorf("database: parse DSN: invalid configuration")
	}
	applyPoolConfig(poolCfg, cfg)

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("database: create pool: %w", err)
	}

	db := &DB{pool: pool}
	if err := db.pingRetry(ctx, cfg.ConnectAttempts, cfg.ConnectBackoff, cfg.ConnectTimeout); err != nil {
		pool.Close()
		return nil, err
	}
	return db, nil
}
