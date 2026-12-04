package shorten

import (
	"context"
	"errors"

	kinds "urlshortener/internal/errors"
)

// Repository is the persistence interface the use case consumes,
// implemented by a technology (the slice's data package). Save persists
// the ShortURL aggregate, returning ErrCodeCollision when the code's
// unique index rejects the insert.
type Repository interface {
	Save(ctx context.Context, su ShortURL) error
}

// CodeGenerator is the code source the use case consumes: the slice
// decides WHAT a code is, the technology decides WHERE the sequence
// comes from. Collision retry is not here — the use case sees the
// repository, so the loop is its job.
type CodeGenerator interface {
	NextSequence() (uint64, error)
}

// ErrCodeCollision is matched via errors.Is when the unique index
// rejects a save.
var ErrCodeCollision = errors.New("shorten: code collision")

// ErrCodeGenerationExhausted is returned when every bounded retry
// collided: saturated infrastructure, Internal kind (5xx in HTTP).
var ErrCodeGenerationExhausted = kinds.Declare(kinds.Internal, "could not generate a unique short code after the allowed attempts")

// maxCodeAttempts bounds the collision retry loop (each collision
// consumes a fresh sequence); internal constant, not an env knob.
const maxCodeAttempts = 3

// UseCase creates short URLs: pure orchestration coordinating entity
// construction with persistence and code generation.
type UseCase struct {
	repo Repository
	gen  CodeGenerator
}

// NewUseCase constructs the use case. repo and gen are commonly the
// same technology but separate interfaces: they fail and scale
// independently.
func NewUseCase(repo Repository, gen CodeGenerator) *UseCase {
	return &UseCase{repo: repo, gen: gen}
}

// Create validates and persists a new short URL and returns the built
// ShortURL entity; composing the public "short_url" is the
// presentation's job. Validation happens before the sequence is
// consumed, so rejected input persists nothing and burns no sequence; a
// uniqueness collision retries with a fresh sequence up to
// maxCodeAttempts.
//
// Returned errors, matched via errors.Is: validation sentinels (422);
// ErrCodeGenerationExhausted after all retries (500); anything else is
// a technology failure propagated as-is (Internal).
func (uc *UseCase) Create(ctx context.Context, longURL string) (ShortURL, error) {
	for attempt := 0; attempt < maxCodeAttempts; attempt++ {
		// Re-validating each attempt keeps a ShortURL never invalid.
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
