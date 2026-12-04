// Package valueobjects holds the shorten slice's constructor-validated value objects.
package valueobjects

import (
	"fmt"

	"net/url"
	"strings"

	kinds "urlshortener/internal/errors"
)

var (
	errEmptyLongURL     = validationError("the long URL must be a non-empty http/https URL")
	errInvalidLongURL   = validationError("the provided URL is not a valid absolute http/https URL")
	errInvalidURLScheme = validationError("only http and https URLs are allowed")
)

type validationError string

func (e validationError) Error() string         { return string(e) }
func (e validationError) ErrorKind() kinds.Kind { return kinds.Validation }

// LongURL is the validated URL value the system redirects to.
type LongURL struct {
	value string
}

// NewLongURL applies the URL rules and returns the value object, returning a Kinded validation error with fixed user-safe text on failure.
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

// String returns the validated URL text.
func (l LongURL) String() string { return l.value }

// NewLongURLStored builds the value object from stored data without re-running the rules.
func NewLongURLStored(storedValue string) LongURL { return LongURL{value: storedValue} }
