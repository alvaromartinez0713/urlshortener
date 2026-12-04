package redirect

import (
	"context"

	"urlshortener/internal/redirect/valueobjects"
)

// Finder is the read interface the use case consumes: the source of
// truth. Owned by its consumer (declared next to the use case);
// implemented by technologies. Resolve returns the stored long URL for
// the code, or NotFound when no row matches it.
type Finder interface {
	Resolve(ctx context.Context, code string) (string, error)
}

// Cache is the fast read source the use case consumes (a technology
// client behind the composition root; the core only knows THAT a fast
// source exists, never HOW it caches).
//
//   - Get returns the stored target under code, whether it was found,
//     and any infrastructure error.
//   - Put stores the target under code. Values are immutable in v1, so
//     no invalidation exists or is needed.
type Cache interface {
	Get(ctx context.Context, code string) (longURL string, found bool, err error)
	Put(ctx context.Context, code string, longURL string) error
}

// UseCase resolves codes to their targets. Pure orchestration: cache-
// first read path with silent degradation. It never logs: a cache
// failure is DEGRADED here (treated as a miss / best-effort ignored)
// and REPORTED by the adapter that experienced it.
type UseCase struct {
	finder Finder
	cache  Cache
}

// NewUseCase constructs the use case over its read interfaces. Both are
// required: finder is the source of truth, cache the fast read source in
// front of it.
func NewUseCase(finder Finder, cache Cache) *UseCase {
	return &UseCase{finder: finder, cache: cache}
}

// Resolve maps code to the long URL it redirects to.
//
// Flow: a cheap possibility check, then the cache-first read path:
//
//  1. Cache.Get — a HIT returns the cached target WITHOUT calling the
//     Finder.
//  2. On a MISS (or a Get error), the Finder (the source of truth)
//     resolves the code, and the resolved target is Put into the cache.
//     Only POSITIVE results are cached: a miss is NOT stored (negative
//     caching is out of scope here), so probes of nonexistent codes
//     keep reaching the Finder.
//  3. Resilience: a cache failure must NEVER fail the redirect — a Get
//     error is treated as a miss (fall back to the source of truth) and
//     a Put error is ignored. A degraded cache degrades performance,
//     never availability.
//
// The set of codes that can exist is exactly the set of the shorten
// slice's Base62 outputs; the shape predicate lives in this slice's code
// value object (kept in sync by the pinning acceptance crosscheck). A
// code outside the alphabet can never have a row, so it is answered as
// NotFound WITHOUT touching either interface — a correct fast path that
// keeps garbage probes off the database and the cache.
//
// The empty code is covered by the same rule and is deliberately NOT a
// distinct error: it can never be stored, so it is semantically a
// nonexistent code. (In practice the mounted route never even delivers
// an empty code — Gin matches "/" to no route and the api package's
// NoRoute handler answers 404 — but the use case guards it anyway so the
// invariant holds independently of routing.)
//
// Returned errors: NotFound when the code matches nothing; anything
// else — technology failure from the Finder, propagated as-is
// (Internal). Cache errors never reach the caller.
func (uc *UseCase) Resolve(ctx context.Context, code string) (Redirect, error) {
	if !valueobjects.IsPossible(code) {
		return Redirect{}, NotFound
	}

	hits, found, err := uc.cache.Get(ctx, code)
	if err == nil && found {
		return Redirect{code: code, longURL: hits}, nil
	}

	// Get error → degraded, treated as a miss. The failing adapter
	// reports itself — the core only decides the outcome: fall through
	// to the source of truth.
	target, err := uc.finder.Resolve(ctx, code)
	if err != nil {
		return Redirect{}, err
	}

	// Best-effort populate, POSITIVE results only: a Put error is
	// degraded and reported by the adapter.
	_ = uc.cache.Put(ctx, code, target)
	return Redirect{code: code, longURL: target}, nil
}

// LongURL exposes the resolved target for the HTTP presentation.
func (r Redirect) LongURL() string { return r.longURL }
