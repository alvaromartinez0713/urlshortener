package shorten

import (
	"context"
	"errors"

	kinds "urlshortener/internal/errors"
)

// Repository is the persistence interface the use case consumes: owned by
// its consumer (the interface lives next to the use case), implemented by
// technologies (the slice's data package today).
//
// Save persists the ShortURL aggregate. It returns ErrCodeCollision when
// the code's unique index rejects the insert; any other infrastructure
// error as produced by its technology.
//
// The write intentionally returns no record: the use case already holds
// the entity it built. Read access belongs to the redirect slice,
// which owns its own read interface ("Finder").
type Repository interface {
	Save(ctx context.Context, su ShortURL) error
}

// CodeGenerator is the code source the use case consumes. The slice
// decides WHAT a code is (Base62 of a sequence value, see valueobjects);
// the technology decides WHERE the sequence comes from (a Postgres
// bigserial today).
//
// Collision retry is deliberately NOT here: detecting a collision
// requires the repository, so the retry loop is THIS use case's job.
type CodeGenerator interface {
	NextSequence() (uint64, error)
}

// Orchestration errors of this use case. The collision sentinel is
// matched by data (errors.Is) when the unique index rejects; exhausted
// declares its Kind (Internal: saturated infrastructure, not a bad
// request).
var ErrCodeCollision = errors.New("shorten: code collision")

// ErrCodeGenerationExhausted is returned when every bounded retry attempt
// collided. Reaching it means the keyspace is pathologically saturated;
// it declares the Internal kind (it maps to 5xx in HTTP, and its text is
// user-safe).
var ErrCodeGenerationExhausted = kinds.Declare(kinds.Internal, "could not generate a unique short code after the allowed attempts")

// maxCodeAttempts bounds the collision retry loop: on a unique-index
// collision the use case consumes a fresh sequence and saves again. Three
// attempts is already astronomically generous for a 62^n keyspace fed by
// a monotonic sequence; a bound keeps the loop provably terminating
// (internal orchestration constant, not an env knob).
const maxCodeAttempts = 3

// UseCase creates short URLs. Pure orchestration: it coordinates the
// entity construction (validate + code assignment) with persistence and
// code generation — it holds no business rule (those live in the entity
// and its value objects) and makes no transport decision.
type UseCase struct {
	repo Repository
	gen  CodeGenerator
}

// NewUseCase constructs the use case. repo and gen are commonly the same
// technology (the postgres repository also implements CodeGenerator via
// the urls_id sequence), but they are separate interfaces on purpose:
// code generation and persistence fail and scale independently.
func NewUseCase(repo Repository, gen CodeGenerator) *UseCase {
	return &UseCase{repo: repo, gen: gen}
}

// Create validates and persists a new short URL and returns the built
// ShortURL ENTITY: the use case speaks in domain terms only — it renders
// no presentation. Composing the public "short_url" is the API
// presentation's job.
//
// Flow: the entity builds itself (validation + code assignment) and only
// then is it persisted. Because NewShortURL validates before consuming a
// sequence, rejected input persists nothing and burns no sequence. A
// uniqueness collision on save retries with a fresh sequence, bounded by
// maxCodeAttempts.
//
// Returned errors, matched via errors.Is:
//
//   - valueobjects validation sentinels (or their wrapped chains) —
//     client-supplied invalid input (Validation kind, 422 in HTTP);
//   - ErrCodeGenerationExhausted after all retries (Internal, 500);
//   - anything else — technology failure from the interfaces,
//     propagated as-is (Internal).
func (uc *UseCase) Create(ctx context.Context, longURL string) (ShortURL, error) {
	for attempt := 0; attempt < maxCodeAttempts; attempt++ {
		// Entity construction re-validates each attempt, which is free
		// and keeps the invariant: a ShortURL is never invalid.
		su, err := NewShortURL(longURL, uc.gen)
		if err != nil {
			return ShortURL{}, err
		}

		err = uc.repo.Save(ctx, su)
		switch {
		case err == nil:
			return su, nil
		case errors.Is(err, ErrCodeCollision):
			continue // fresh sequence, fresh code, try again
		default:
			return ShortURL{}, errors.Join(
				kinds.Declare(kinds.Internal, "saving the short url failed"), err)
		}
	}
	return ShortURL{}, ErrCodeGenerationExhausted
}
