// Package data holds the repositories of the shorten slice: the concrete
// implementations of the interfaces this slice's use cases declare. It
// uses technology clients (drivers) and the pool they provide; it makes
// no business decision — it stores what the domain gives it and maps
// storage outcomes onto the declared orchestration errors.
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
// UNIQUE` in migration 0001 (Postgres default name: table + column +
// _key). Matching on constraint name — not just the 23505 class — keeps
// ErrCodeCollision precise: a hypothetical future unique constraint on
// another column must not be mistaken for a code collision.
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

// Save implements shorten.Repository: one INSERT, nothing else.
//
// A unique violation on urls_code_key maps to shorten.ErrCodeCollision so
// the use case can run its retry. Every other failure is returned
// wrapped with context — the slice does not attempt to interpret storage
// outages.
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

// NextSequence implements shorten.CodeGenerator: the technology decides
// WHERE the sequence comes from (the urls_id identity sequence backing
// the id column); the slice already decided WHAT a code is.
//
// Documented trade-off (deliberate): if a process reads a sequence and
// then fails to insert, the sequence value is consumed and the code
// never exists — a gap. Gaps are FINE: codes stay unique, opaque and
// monotonic-ish; nothing in the specs requires gaplessness, and
// enforcing it would serialize every insert. Prefer simple uniqueness.
//
// The interface is context-free (domain decision: no context plumbing in
// the core); this adapter runs it under its own SHORT deadline. The
// pool's server-side statement_timeout (set by drivers/postgres Connect)
// is the second line of defense.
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

// urlRow is the internal persistence shape of the row this repository
// reads. It is deliberately private: storage details never cross the
// repository boundary — the read side maps rows straight to the slice's
// entity (trusted rehydration, NewShortURLFromRepository), and no DTO
// shape is stacked on top until a query really needs a different one.
type urlRow struct {
	Code    string
	LongURL string
}

var _ = pgx.ErrNoRows // imported for the FindByCode error equivalence used by tests
