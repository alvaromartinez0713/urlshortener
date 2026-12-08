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

// Canonical returns a normalized form of the URL for dedup: scheme and host in
// lowercase and no trailing slash when the path is exactly "/". Distinguishing
// paths (e.g. "/a/" against "/a") are NOT folded: a trailing slash there is
// semantically distinct. Callers run it on already-validated values.
func (l LongURL) Canonical() string {
	parsed, err := url.Parse(l.value)
	if err != nil {
		return l.value
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	if parsed.Path == "/" {
		parsed.Path = ""
	}
	return parsed.String()
}

// NewLongURLStored builds the value object from stored data without re-running the rules.
func NewLongURLStored(storedValue string) LongURL { return LongURL{value: storedValue} }
