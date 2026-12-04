// Package data holds the repositories of the shorten slice: the concrete
// implementations of its use cases' interfaces, mapping storage outcomes
// onto the declared orchestration errors.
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

// pgErrUniqueViolation is the Postgres SQLSTATE for a unique constraint
// violation (integrity_constraint_violation class 23, 23505).
const pgErrUniqueViolation = "23505"

// codeUniqueConstraint is the constraint backing `code TEXT NOT NULL
// UNIQUE` (Postgres default name). Matching on the constraint name — not
// just the 23505 class — keeps ErrCodeCollision precise.
const codeUniqueConstraint = "urls_code_key"

// PostgresRepository implements the shorten slice's persistence
// interfaces (Repository + CodeGenerator) over a pgx pool.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository constructs the repository over an established
// pool (owned by the composition root through drivers/postgres).
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

// Save implements shorten.Repository: one INSERT. A unique violation on
// urls_code_key maps to shorten.ErrCodeCollision so the use case can
// retry; other failures are returned wrapped, uninterpreted.
func (r *PostgresRepository) Save(ctx context.Context, su shorten.ShortURL) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO urls (code, long_url) VALUES ($1, $2)`,
		su.Code(), su.Target(),
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) &&
			pgErr.Code == pgErrUniqueViolation &&
			pgErr.ConstraintName == codeUniqueConstraint {
			return shorten.ErrCodeCollision
		}
		return fmt.Errorf("shorten: save short url: %w", err)
	}
	return nil
}

// NextSequence implements shorten.CodeGenerator, reading the urls_id
// identity sequence. Deliberate trade-off: an insert that never happens
// after a sequence read leaves a gap — codes stay unique and opaque, and
// gaplessness would serialize every insert.
//
// The interface is context-free; this adapter runs it under its own short
// deadline, with the pool's statement_timeout (drivers/postgres Connect)
// as the second line of defense.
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

// urlRow is the private persistence shape of the row this repository
// reads; storage details never cross the repository boundary.
type urlRow struct {
	Code    string
	LongURL string
}

var _ = pgx.ErrNoRows // imported for the FindByCode error equivalence used by tests
