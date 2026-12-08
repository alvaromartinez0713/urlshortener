// Package data holds the concrete persistence adapters of the shorten slice.
package data

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"urlshortener/internal/shorten"
)

const pgErrUniqueViolation = "23505"

const codeUniqueConstraint = "urls_code_key"

const longURLUniqueConstraint = "urls_long_url_value_key"

// PostgresRepository implements the shorten slice's persistence interfaces over a pgx pool.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository constructs the repository over an established pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

// Save inserts the ShortURL, mapping a urls_code_key unique violation to shorten.ErrCodeCollision
// and a urls_long_url_value_key violation to shorten.ErrURLExists (concurrent dedup race).
func (r *PostgresRepository) Save(ctx context.Context, su shorten.ShortURL) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO urls (code, long_url_canonical, long_url) VALUES ($1, $2, $2)`,
		su.Code(), su.Target(),
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgErrUniqueViolation {
			switch pgErr.ConstraintName {
			case codeUniqueConstraint:
				return shorten.ErrCodeCollision
			case longURLUniqueConstraint:
				return shorten.ErrURLExists
			}
		}
		return fmt.Errorf("shorten: save short url: %w", err)
	}
	return nil
}

// FindExisting locates the mapping stored for the canonical target, if any.
func (r *PostgresRepository) FindExisting(ctx context.Context, canonicalTarget string) (shorten.ShortURL, bool, error) {
	row := r.pool.QueryRow(ctx,
		`SELECT code, long_url FROM urls WHERE long_url_canonical = $1 LIMIT 1`,
		canonicalTarget,
	)
	su, err := scanShortURL(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return shorten.ShortURL{}, false, nil
	}
	if err != nil {
		return shorten.ShortURL{}, false, fmt.Errorf("shorten: find existing: %w", err)
	}
	return su, true, nil
}

// rowScanner abstracts pgxpool rows and QueryRow.
type rowScanner interface {
	Scan(dest ...any) error
}

func scanShortURL(row rowScanner) (shorten.ShortURL, error) {
	var code, longURL string
	if err := row.Scan(&code, &longURL); err != nil {
		return shorten.ShortURL{}, err
	}
	return shorten.NewShortURLFromRepository(code, longURL)
}

// NextSequence reads the urls_id identity sequence under its own short deadline.
func (r *PostgresRepository) NextSequence() (uint64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var seq uint64
	err := r.pool.QueryRow(ctx, `SELECT nextval('urls_id_seq')`).Scan(&seq)
	if err != nil {
		return 0, fmt.Errorf("shorten: next sequence: %w", err)
	}
	return seq, nil
}

type urlRow struct {
	Code    string
	LongURL string
}

var _ = pgx.ErrNoRows
