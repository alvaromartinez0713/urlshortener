// Package valueobjects holds the shorten slice's value objects: the
// constructor-validated carriers of its attribute rules.
package valueobjects

import (
	"fmt"

	"net/url"
	"strings"

	kinds "urlshortener/internal/errors"
)

// Validation errors of the attribute rules: fixed user-safe text, raw
// input never embedded, each declaring its transport-neutral Kind.
var (
	errEmptyLongURL     = validationError("the long URL must be a non-empty http/https URL")
	errInvalidLongURL   = validationError("the provided URL is not a valid absolute http/https URL")
	errInvalidURLScheme = validationError("only http and https URLs are allowed")
)

// validationError is a user-safe attribute-rule failure declaring its
// transport-neutral Kind; raw input only ever wraps into chains (logs).
type validationError string

func (e validationError) Error() string         { return string(e) }
func (e validationError) ErrorKind() kinds.Kind { return kinds.Validation }

// LongURL is the validated URL value the system redirects to (rules in
// NewLongURL). Sealed: the only way to build one is NewLongURL.
type LongURL struct {
	value string
}

// NewLongURL applies the URL rules and returns the value object:
// non-empty after trimming surrounding whitespace (input hygiene; the
// stored target keeps its trimmed form), parseable as an absolute URL,
// scheme http/https only (javascript:/data: are the classic phishing
// vector for a redirector), host non-empty, and no userinfo — the one
// deliberate extra rule. Fragments and query strings are preserved.
//
// Raw offending input appears only in wrapped chain errors for logs; the
// wrapped sentinel carries the fixed user-safe text and matches
// errors.Is. On error the value is the zero.
func NewLongURL(raw string) (LongURL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return LongURL{}, errEmptyLongURL
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return LongURL{}, fmt.Errorf("%w: %q is not a parseable url", errInvalidLongURL, trimmed)
	}

	switch {
	case parsed.Scheme == "":
		return LongURL{}, fmt.Errorf("%w: %q has no scheme", errInvalidLongURL, trimmed)
	case parsed.Scheme != "http" && parsed.Scheme != "https":
		return LongURL{}, fmt.Errorf("%w: %q (scheme %q)", errInvalidURLScheme, trimmed, parsed.Scheme)
	case parsed.Host == "":
		return LongURL{}, fmt.Errorf("%w: %q has no host", errInvalidLongURL, trimmed)
	case parsed.User != nil:
		return LongURL{}, fmt.Errorf("%w: %q contains userinfo", errInvalidLongURL, trimmed)
	}

	return LongURL{value: trimmed}, nil
}

// String returns the validated URL text (trimmed form). Immutable.
func (l LongURL) String() string { return l.value }

// NewLongURLStored builds the value object from stored data (trusted
// rehydration): no rule re-run — the value passed the rules at write
// time.
func NewLongURLStored(storedValue string) LongURL { return LongURL{value: storedValue} }
