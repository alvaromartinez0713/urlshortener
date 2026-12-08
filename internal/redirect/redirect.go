// Package redirect is the vertical slice that resolves short codes.
package redirect

import (
	"context"
	"time"

	kinds "urlshortener/internal/errors"
)

// Redirect is the resolution of one short code to its target.
type Redirect struct {
	code    string
	longURL string
}

// NotFound reports that the requested short code does not exist.
var NotFound = notFoundErr{}

// Expired reports that the requested short code exists but its link lifetime ended (410 Gone at the edge).
var Expired = expiredErr{}

type notFoundErr struct{}

func (notFoundErr) Error() string         { return "the requested short code does not exist" }
func (notFoundErr) ErrorKind() kinds.Kind { return kinds.NotFound }

type expiredErr struct{}

func (expiredErr) Error() string         { return "the requested short code has expired" }
func (expiredErr) ErrorKind() kinds.Kind { return kinds.Gone }

// Lookup is one read: the target and, when the link expires, the instant it ended (nil = never).
type Lookup struct {
	LongURL   string
	ExpiresAt *time.Time
}

// Cache is the fast read source in front of the Finder. Entries carry the
// link expiry so the use case can reject stale-expiry hits without a lookup.
type Cache interface {
	Get(ctx context.Context, code string) (Lookup, bool, error)
	Put(ctx context.Context, code string, lookup Lookup) error
}

// Finder is the read interface resolving a code to its stored target and expiry.
type Finder interface {
	Resolve(ctx context.Context, code string) (Lookup, error)
}
