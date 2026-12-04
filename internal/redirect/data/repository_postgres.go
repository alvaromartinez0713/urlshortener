// Package data holds the repository of the redirect slice: the concrete
// Finder over its technology, mapping storage outcomes to slice errors.
package data

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"urlshortener/internal/redirect"
)

// PostgresFinder implements the slice's Finder over a pgx pool.
type PostgresFinder struct {
	pool *pgxpool.Pool
}

// NewPostgresFinder constructs the finder over an established pool.
func NewPostgresFinder(pool *pgxpool.Pool) *PostgresFinder {
	return &PostgresFinder{pool: pool}
}

// Resolve implements redirect.Finder: one SELECT, no business decision —
// pgx.ErrNoRows maps to redirect.NotFound; other failures are returned
// wrapped with context, uninterpreted.
func (f *PostgresFinder) Resolve(ctx context.Context, code string) (string, error) {
	var target string
	err := f.pool.QueryRow(ctx,
		`SELECT long_url FROM urls WHERE code = $1`, code,
	).Scan(&target)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", redirect.NotFound
	}
	if err != nil {
		return "", fmt.Errorf("redirect: find target: %w", err)
	}
	return target, nil
}
