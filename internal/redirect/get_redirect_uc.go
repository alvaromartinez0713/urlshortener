package redirect

import (
	"context"

	"urlshortener/internal/redirect/valueobjects"
)

// Finder is the read interface the use case consumes (owned by its
// consumer, implemented by technologies): the source of truth. Resolve
// returns the stored target for the code, or NotFound when no row matches.
type Finder interface {
	Resolve(ctx context.Context, code string) (string, error)
}

// Cache is the fast read source in front of the Finder: Get returns the
// stored target under code, whether it was found, and any infrastructure
// error; Put stores it (values are immutable, so no invalidation is
// needed).
type Cache interface {
	Get(ctx context.Context, code string) (longURL string, found bool, err error)
	Put(ctx context.Context, code string, longURL string) error
}

// UseCase resolves codes to their targets: a cache-first read path with
// silent degradation. It never logs — the failing adapter reports itself.
type UseCase struct {
	finder Finder
	cache  Cache
}

// NewUseCase constructs the use case over its read interfaces; both are
// required.
func NewUseCase(finder Finder, cache Cache) *UseCase {
	return &UseCase{finder: finder, cache: cache}
}

// Resolve maps code to the long URL it redirects to.
//
// A cheap shape check first: a code outside the shorten slice's Base62
// alphabet — and the empty code — can never have a row, so it is
// answered as NotFound without touching either interface, keeping
// garbage probes off the database and the cache.
//
// Read path, cache-first with silent degradation: a Cache.Get hit
// returns without calling the Finder; on a miss (or a Get error,
// treated as a miss) the Finder resolves and the target is Put into the
// cache — positive results only, no negative caching. A cache failure
// must never fail the redirect: it degrades performance, never
// availability, and its errors are reported by the failing adapter,
// never surfaced.
//
// Returned errors: NotFound when the code matches nothing; anything
// else — a Finder technology failure, propagated as-is (Internal).
// Cache errors never reach the caller.
func (uc *UseCase) Resolve(ctx context.Context, code string) (Redirect, error) {
	if !valueobjects.IsPossible(code) {
		return Redirect{}, NotFound
	}

	hits, found, err := uc.cache.Get(ctx, code)
	if err == nil && found {
		return Redirect{code: code, longURL: hits}, nil
	}

	// Get error → degraded, treated as a miss; the failing adapter
	// reports itself.
	target, err := uc.finder.Resolve(ctx, code)
	if err != nil {
		return Redirect{}, err
	}

	// Best-effort populate, positive results only.
	_ = uc.cache.Put(ctx, code, target)
	return Redirect{code: code, longURL: target}, nil
}

// LongURL exposes the resolved target for the HTTP presentation.
func (r Redirect) LongURL() string { return r.longURL }
