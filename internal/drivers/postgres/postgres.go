// Package postgres is the database client of the drivers layer: it owns
// connecting to PostgreSQL and running embedded migrations. Slices' data
// packages build their own queries over the pool it provides.
package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Connect establishes the pool over databaseURL. A server-side
// statement_timeout is set as a runtime param on every connection, so a hung
// query is terminated by Postgres instead of running unbounded. ctx bounds
// only the connect/initialization phase.
func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("postgres: parse database url: %w", err)
	}
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "10000"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("postgres: connect: %w", err)
	}
	return pool, nil
}
