package shorten

import (
	"context"
	"errors"
	"time"

	kinds "urlshortener/internal/errors"
	"urlshortener/internal/shorten/valueobjects"
)

// ErrURLExists reports that the URL's long_url unique index rejected the save;
// the caller re-reads the existing mapping and returns it instead.
var ErrURLExists = errors.New("shorten: long url already exists")

// Repository persists a ShortURL, returning ErrCodeCollision when the code's unique index rejects the insert.
type Repository interface {
	Save(ctx context.Context, su ShortURL) error
	// FindExisting locates the stored mapping (if any) for the canonical target.
	FindExisting(ctx context.Context, canonicalTarget string) (ShortURL, bool, error)
}

// CodeGenerator supplies the next short code, drawn randomly (S4): an opaque
// fixed-length base62 string the use case stores as-is. Implementations live
// in outer rings (crypto/rand driver, test fakes).
type CodeGenerator interface {
	NextCode(ctx context.Context) (string, error)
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

// CreatedShortURL reports whether Create persisted a new mapping or found an existing one for the same target.
type CreatedShortURL struct {
	ShortURL
	Created bool
}

// CreateOptions carries the optional creation settings.
type CreateOptions struct {
	// ExpiresAt bounds the link lifetime (nil = never expires); must be in the future when set.
	ExpiresAt *time.Time
}

// Create validates, deduplicates and persists a new short URL, retrying code collisions with a fresh sequence up to the attempt bound.
// An already-stored target returns its existing mapping without touching the generator (Created=false).
func (uc *UseCase) Create(ctx context.Context, longURL string, opts CreateOptions) (CreatedShortURL, error) {
	target, err := valueobjects.NewLongURL(longURL)
	if err != nil {
		return CreatedShortURL{}, err
	}

	// Check-first dedup; the long_url unique index is the race-safe backstop.
	existing, found, err := uc.repo.FindExisting(ctx, target.Canonical())
	if err != nil {
		return CreatedShortURL{}, errors.Join(
			kinds.Declare(kinds.Internal, "dedup lookup failed"), err)
	}
	if found {
		return CreatedShortURL{ShortURL: existing}, nil
	}

	for attempt := 0; attempt < maxCodeAttempts; attempt++ {
		su, err := NewShortURL(ctx, longURL, uc.gen, opts.ExpiresAt)
		if err != nil {
			return CreatedShortURL{}, err
		}

		err = uc.repo.Save(ctx, su)
		switch {
		case err == nil:
			return CreatedShortURL{ShortURL: su, Created: true}, nil
		case errors.Is(err, ErrCodeCollision):
			continue
		case errors.Is(err, ErrURLExists):
			// A concurrent writer stored the same target first: serve it instead of failing.
			existing, found, ferr := uc.repo.FindExisting(ctx, target.Canonical())
			if ferr == nil && found {
				return CreatedShortURL{ShortURL: existing}, nil
			}
			return CreatedShortURL{}, errors.Join(
				kinds.Declare(kinds.Internal, "saving the short url raced an existing one"), err)
		default:
			return CreatedShortURL{}, errors.Join(
				kinds.Declare(kinds.Internal, "saving the short url failed"), err)
		}
	}
	return CreatedShortURL{}, ErrCodeGenerationExhausted
}

// Creator is the input port of the create-short-url use case. Outer rings
// (the HTTP adapter) depend on this interface, not on the concrete UseCase.
type Creator interface {
	Create(ctx context.Context, rawLongURL string, opts CreateOptions) (CreatedShortURL, error)
}
