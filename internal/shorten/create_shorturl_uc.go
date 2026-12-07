package shorten

import (
	"context"
	"errors"

	kinds "urlshortener/internal/errors"
)

// Repository persists a ShortURL, returning ErrCodeCollision when the code's unique index rejects the insert.
type Repository interface {
	Save(ctx context.Context, su ShortURL) error
}

// CodeGenerator supplies the next sequence value from which a code is built.
type CodeGenerator interface {
	NextSequence() (uint64, error)
}

// ErrCodeCollision reports that the code's unique index rejected a save.
var ErrCodeCollision = errors.New("shorten: code collision")

// ErrCodeGenerationExhausted is returned when every bounded retry collided.
var ErrCodeGenerationExhausted = kinds.Declare(kinds.Internal, "could not generate a unique short code after the allowed attempts")

const maxCodeAttempts = 3

// UseCase creates short URLs, coordinating entity construction with persistence and code generation.
type UseCase struct {
	repo Repository
	gen  CodeGenerator
}

// NewUseCase constructs the use case over its repository and code generator.
func NewUseCase(repo Repository, gen CodeGenerator) *UseCase {
	return &UseCase{repo: repo, gen: gen}
}

// Create validates and persists a new short URL, retrying code collisions with a fresh sequence up to the attempt bound.
func (uc *UseCase) Create(ctx context.Context, longURL string) (ShortURL, error) {
	for attempt := 0; attempt < maxCodeAttempts; attempt++ {
		su, err := NewShortURL(longURL, uc.gen)
		if err != nil {
			return ShortURL{}, err
		}

		err = uc.repo.Save(ctx, su)
		switch {
		case err == nil:
			return su, nil
		case errors.Is(err, ErrCodeCollision):
			continue
		default:
			return ShortURL{}, errors.Join(
				kinds.Declare(kinds.Internal, "saving the short url failed"), err)
		}
	}
	return ShortURL{}, ErrCodeGenerationExhausted
}

// Creator is the input port of the create-short-url use case. Outer rings
// (the HTTP adapter) depend on this interface, not on the concrete UseCase.
type Creator interface {
	Create(ctx context.Context, rawLongURL string) (ShortURL, error)
}
