package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DBMode string

const (
	DBModeLocal DBMode = "local"
	DBModeNeon  DBMode = "neon"
)

// PoolLimits lets callers tune the connection pool without touching the defaults.
// Leave MaxOpenConns at 0 and MinConns as nil to let the DB mode pick sensible values.
// Set MinConns to a pointer (even &0) when you want to explicitly override the floor —
// a nil here means "I don't care, use whatever the mode prefers".
type PoolLimits struct {
	MaxOpenConns    int
	MinConns        *int // nil = use DB-mode default; non-nil (including 0) = explicit override
	ConnMaxLifetime time.Duration
}

func NewPool(ctx context.Context, databaseURL string, mode DBMode, limits PoolLimits) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parsing database URL: %w", err)
	}

	// Sanity-check the caller's inputs before touching any config.
	// MinConns only needs checking when it was actually provided — nil means "use default".
	if limits.MaxOpenConns < 0 {
		return nil, fmt.Errorf("pool limits must be non-negative")
	}
	if limits.MinConns != nil && *limits.MinConns < 0 {
		return nil, fmt.Errorf("pool limits must be non-negative")
	}
	if limits.ConnMaxLifetime < 0 {
		return nil, fmt.Errorf("pool max lifetime must be non-negative")
	}

	var (
		maxOpenConns      int
		minConns          int
		connMaxLifetime   time.Duration
		maxConnIdleTime   time.Duration
		healthCheckPeriod time.Duration
		connectTimeout    time.Duration
	)
	// Each DB mode has its own sensible starting point.
	// Neon is a serverless cloud DB, so we keep the pool small and connections short-lived.
	// Local is a regular Postgres instance, so we can afford more open connections and longer lifetimes.
	switch mode {
	case DBModeNeon:
		maxOpenConns = 10
		minConns = 0
		connMaxLifetime = 30 * time.Minute
		maxConnIdleTime = 5 * time.Minute
		healthCheckPeriod = 30 * time.Second
		connectTimeout = 10 * time.Second

		config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
			_, err := conn.Exec(ctx, "SET statement_timeout = '30s'")
			return err
		}
	default: // local
		maxOpenConns = 25
		minConns = 5
		connMaxLifetime = 1 * time.Hour
		maxConnIdleTime = 30 * time.Minute
		healthCheckPeriod = 1 * time.Minute
		connectTimeout = 5 * time.Second
	}

	// If the caller gave us explicit values, those win over the mode defaults.
	// For MinConns we check for nil rather than > 0, because zero is a valid and meaningful choice
	// (e.g. you genuinely want no idle connections kept open).
	if limits.MaxOpenConns > 0 {
		maxOpenConns = limits.MaxOpenConns
	}
	if limits.MinConns != nil {
		minConns = *limits.MinConns
	}
	if limits.ConnMaxLifetime > 0 {
		connMaxLifetime = limits.ConnMaxLifetime
	}
	// A pool that keeps more idle connections than it allows open makes no sense.
	if minConns > maxOpenConns {
		return nil, fmt.Errorf("min conns (%d) cannot exceed max open conns (%d)", minConns, maxOpenConns)
	}

	config.MaxConns = int32(maxOpenConns)
	config.MinConns = int32(minConns)
	config.MaxConnLifetime = connMaxLifetime
	config.MaxConnIdleTime = maxConnIdleTime
	config.HealthCheckPeriod = healthCheckPeriod
	config.ConnConfig.ConnectTimeout = connectTimeout

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("creating connection pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pinging database: %w", err)
	}

	return pool, nil
}

// WithRetry retries a function once after a 500ms delay on connection errors (handles Neon cold starts).
func WithRetry[T any](ctx context.Context, fn func(ctx context.Context) (T, error)) (T, error) {
	result, err := fn(ctx)
	if err == nil {
		return result, nil
	}

	// Check if it's a connection error worth retrying
	if isConnectionError(err) {
		time.Sleep(500 * time.Millisecond)
		return fn(ctx)
	}

	return result, err
}

func isConnectionError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	for _, s := range []string{"connection refused", "connection reset", "broken pipe", "EOF", "timeout"} {
		if contains(msg, s) {
			return true
		}
	}
	return false
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && searchString(s, substr)
}

func searchString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
