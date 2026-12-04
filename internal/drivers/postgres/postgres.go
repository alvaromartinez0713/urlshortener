// Package postgres is the DATABASE CLIENT of the drivers layer: it owns
// connecting to PostgreSQL and running the embedded migrations. It knows
// nothing about the slices' repositories — each slice's data package
// builds its own queries over the pool this client provides.
package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Connect establishes the pool over databaseURL:
//
// Real per-query timeouts: statement_timeout is set as a server-side
// runtime param on EVERY connection, so a hung query is terminated by
// Postgres instead of running unbounded. ctx bounds only the
// connect/initialization phase; callers give it its own deadline,
// separate from any migration budget.
func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("postgres: parse database url: %w", err)
	}
	// 10s is far above every legitimate query in this schema (single-row
	// SELECT/INSERT, goose DDL) and far below a hung-forever query.
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "10000"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("postgres: connect: %w", err)
	}
	return pool, nil
}
