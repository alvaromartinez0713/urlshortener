// Package redirect is the vertical slice that resolves short codes.
package redirect

import (
	"context"
	"errors"
	"time"

	"urlshortener/internal/redirect/valueobjects"
)

// Meter is the observability port of the get-redirect use case. Outer rings implement it.
type Meter interface {
	// ObserveResolve reports one resolution with its outcome and whether the cache admitted it.
	ObserveResolve(result string, cached bool)
}

// Resolution outcomes for the meter.
const (
	ResultOK       = "resolved"
	ResultNotFound = "not_found"
	ResultExpired  = "expired"
	ResultError    = "error"
)

// UseCase resolves codes to their targets through a cache-first read path.
type UseCase struct {
	finder Finder
	cache  Cache
	meter  Meter
}

// NewUseCase constructs the use case over its read interfaces.
func NewUseCase(finder Finder, cache Cache) *UseCase {
	return &UseCase{finder: finder, cache: cache}
}

// WithMeter attaches the observability meter; composition-root only.
func (uc *UseCase) WithMeter(m Meter) *UseCase {
	uc.meter = m
	return uc
}

func (uc *UseCase) observe(result string, cached bool) {
	if uc.meter != nil {
		uc.meter.ObserveResolve(result, cached)
	}
}

// Resolve maps a code to its stored target, degrading silently when the cache
// fails and never serving an entry whose link expiry has passed (S6).
func (uc *UseCase) Resolve(ctx context.Context, code string) (Redirect, error) {
	if !valueobjects.IsPossible(code) {
		return Redirect{}, NotFound
	}

	entry, found, err := uc.cache.Get(ctx, code)
	if err == nil && found {
		if expiredNow(entry.ExpiresAt) {
			// No write path extends a link's expiry, so an expired cache hit is
			// authoritative: serve 410 without a lookup.
			uc.observe(ResultExpired, true)
			return Redirect{}, Expired
		}
		uc.observe(ResultOK, true)
		return Redirect{code: code, longURL: entry.LongURL}, nil
	}

	lookup, err := uc.finder.Resolve(ctx, code)
	if err != nil {
		result := ResultError
		switch {
		case errors.Is(err, NotFound):
			result = ResultNotFound
		case errors.Is(err, Expired):
			result = ResultExpired
		}
		uc.observe(result, false)
		return Redirect{}, err
	}
	if expiredNow(lookup.ExpiresAt) {
		uc.observe(ResultExpired, false)
		return Redirect{}, Expired
	}

	_ = uc.cache.Put(ctx, code, lookup)
	uc.observe(ResultOK, false)
	return Redirect{code: code, longURL: lookup.LongURL}, nil
}

// expiredNow reports whether a non-nil expiry is already in the past.
func expiredNow(expiresAt *time.Time) bool {
	return expiresAt != nil && !expiresAt.After(time.Now())
}

// LongURL exposes the resolved target for the HTTP presentation.
func (r Redirect) LongURL() string { return r.longURL }

// Resolver is the input port of the get-redirect use case. Outer rings
// (the HTTP adapter) depend on this interface, not on the concrete UseCase.
type Resolver interface {
	Resolve(ctx context.Context, code string) (Redirect, error)
}
