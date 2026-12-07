// Package postgres owns connecting to PostgreSQL and running embedded migrations.
package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Options carries the process-configured budgets for the database lifecycle.
type Options struct {
	// ConnectTimeout bounds establishing the pool.
	ConnectTimeout time.Duration

	// MigrateTimeout bounds applying the embedded migrations once, after connecting.
	MigrateTimeout time.Duration
}

// Connect establishes the pool — with a server-side statement_timeout on every
// connection — and applies the embedded migrations, closing the pool when
// migrations fail. Callers pass their configured budgets via Options.
func Connect(databaseURL string, opts Options) (*pgxpool.Pool, error) {
	if opts.ConnectTimeout <= 0 || opts.MigrateTimeout <= 0 {
		return nil, fmt.Errorf("postgres: connect and migrate timeouts must be positive")
	}

	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("postgres: parse database url: %w", err)
	}
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "10000"

	connectCtx, cancelConnect := context.WithTimeout(context.Background(), opts.ConnectTimeout)
	defer cancelConnect()
	pool, err := pgxpool.NewWithConfig(connectCtx, cfg)
	if err != nil {
		return nil, fmt.Errorf("postgres: connect: %w", err)
	}

	migrateCtx, cancelMigrate := context.WithTimeout(context.Background(), opts.MigrateTimeout)
	defer cancelMigrate()
	if err := runMigrations(migrateCtx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: migrations after connect: %w", err)
	}
	return pool, nil
}
