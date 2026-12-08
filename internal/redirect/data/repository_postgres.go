// Package data holds the repository of the redirect slice.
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

// Resolve looks up the stored target and link expiry for code, mapping pgx.ErrNoRows to redirect.NotFound.
func (f *PostgresFinder) Resolve(ctx context.Context, code string) (redirect.Lookup, error) {
	var lookup redirect.Lookup
	err := f.pool.QueryRow(ctx,
		`SELECT long_url, expires_at FROM urls WHERE code = $1`, code,
	).Scan(&lookup.LongURL, &lookup.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return redirect.Lookup{}, redirect.NotFound
	}
	if err != nil {
		return redirect.Lookup{}, fmt.Errorf("redirect: find target: %w", err)
	}
	return lookup, nil
}
