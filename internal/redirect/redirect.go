// Package redirect is the vertical slice that resolves short codes.
package redirect

import (
	kinds "urlshortener/internal/errors"
)

// Redirect is the resolution of one short code to its target.
type Redirect struct {
	code    string
	longURL string
}

// NotFound reports that the requested short code does not exist.
var NotFound = kinds.Declare(kinds.NotFound, "the requested short code does not exist")
