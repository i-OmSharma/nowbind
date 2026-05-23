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

type PoolLimits struct {
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

func NewPool(ctx context.Context, databaseURL string, mode DBMode, limits PoolLimits) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parsing database URL: %w", err)
	}

	if limits.MaxOpenConns < 0 || limits.MaxIdleConns < 0 {
		return nil, fmt.Errorf("pool limits must be non-negative")
	}
	if limits.ConnMaxLifetime < 0 {
		return nil, fmt.Errorf("pool max lifetime must be non-negative")
	}

	var (
		maxOpenConns      int
		maxIdleConns      int
		connMaxLifetime   time.Duration
		maxConnIdleTime   time.Duration
		healthCheckPeriod time.Duration
		connectTimeout    time.Duration
	)
	switch mode {
	case DBModeNeon:
		maxOpenConns = 10
		maxIdleConns = 0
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
		maxIdleConns = 5
		connMaxLifetime = 1 * time.Hour
		maxConnIdleTime = 30 * time.Minute
		healthCheckPeriod = 1 * time.Minute
		connectTimeout = 5 * time.Second
	}

	if limits.MaxOpenConns > 0 {
		maxOpenConns = limits.MaxOpenConns
	}
	if limits.MaxIdleConns > 0 {
		maxIdleConns = limits.MaxIdleConns
	}
	if limits.ConnMaxLifetime > 0 {
		connMaxLifetime = limits.ConnMaxLifetime
	}
	if maxIdleConns > maxOpenConns {
		return nil, fmt.Errorf("max idle conns (%d) cannot exceed max open conns (%d)", maxIdleConns, maxOpenConns)
	}

	// MaxOpenConns/MaxIdleConns map to pgxpool MaxConns/MinConns.
	config.MaxConns = int32(maxOpenConns)
	config.MinConns = int32(maxIdleConns)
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
