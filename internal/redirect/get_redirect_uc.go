package redirect

import (
	"context"

	"urlshortener/internal/redirect/valueobjects"
)

// Finder is the read interface resolving a code to its stored target.
type Finder interface {
	Resolve(ctx context.Context, code string) (string, error)
}

// Cache is the fast read source in front of the Finder.
type Cache interface {
	Get(ctx context.Context, code string) (longURL string, found bool, err error)
	Put(ctx context.Context, code string, longURL string) error
}

// UseCase resolves codes to their targets through a cache-first read path.
type UseCase struct {
	finder Finder
	cache  Cache
}

// NewUseCase constructs the use case over its read interfaces.
func NewUseCase(finder Finder, cache Cache) *UseCase {
	return &UseCase{finder: finder, cache: cache}
}

// Resolve maps a code to its stored target, degrading silently when the cache fails.
func (uc *UseCase) Resolve(ctx context.Context, code string) (Redirect, error) {
	if !valueobjects.IsPossible(code) {
		return Redirect{}, NotFound
	}

	hits, found, err := uc.cache.Get(ctx, code)
	if err == nil && found {
		return Redirect{code: code, longURL: hits}, nil
	}

	target, err := uc.finder.Resolve(ctx, code)
	if err != nil {
		return Redirect{}, err
	}

	_ = uc.cache.Put(ctx, code, target)
	return Redirect{code: code, longURL: target}, nil
}

// LongURL exposes the resolved target for the HTTP presentation.
func (r Redirect) LongURL() string { return r.longURL }

// Resolver is the input port of the get-redirect use case. Outer rings
// (the HTTP adapter) depend on this interface, not on the concrete UseCase.
type Resolver interface {
	Resolve(ctx context.Context, code string) (Redirect, error)
}
