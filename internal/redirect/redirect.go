// Package redirect is the vertical slice that resolves short codes: it
// is self-contained by design and deliberately does NOT import the
// shorten slice — slices are independent boundaries. Redirect owns the
// minimal model it needs: the Redirect entity and its code value object.
package redirect

import (
	kinds "urlshortener/internal/errors"
)

// Redirect is the slice's entity: the resolution of one short code to
// its target. Elements identity lives in the code; there are no rules
// beyond the composition invariant the rehydration enforces (v1 has no
// "must stay live forever" state to track).
type Redirect struct {
	code    string
	longURL string
}

// NotFound declares the slice's transport-neutral intention: a lookup
// whose subject matched nothing.
var NotFound = kinds.Declare(kinds.NotFound, "the requested short code does not exist")
