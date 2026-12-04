// Package redirect is the vertical slice that resolves short codes:
// self-contained, deliberately importing no other slice; it owns its
// minimal model here.
package redirect

import (
	kinds "urlshortener/internal/errors"
)

// Redirect is the slice's entity: the resolution of one short code to
// its target.
type Redirect struct {
	code    string
	longURL string
}

// NotFound declares the slice's transport-neutral intention: a lookup that matched nothing.
var NotFound = kinds.Declare(kinds.NotFound, "the requested short code does not exist")
