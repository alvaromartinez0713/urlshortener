// Package valueobjects holds the shorten slice's value objects: the
// immutable, constructor-validated carriers of the slice's business
// rules. Every attribute rule of the slice lives here and only here.
package valueobjects

import (
	"fmt"

	"net/url"
	"strings"

	kinds "urlshortener/internal/errors"
)

// Validation errors of the attribute rules. User-safe by review: fixed
// text, raw input never embedded (S25). They declare their
// transport-neutral Kind (standard v11 S9), so any presentation layer
// maps them without the core knowing the transport.
var (
	errEmptyLongURL     = validationError("the long URL must be a non-empty http/https URL")
	errInvalidLongURL   = validationError("the provided URL is not a valid absolute http/https URL")
	errInvalidURLScheme = validationError("only http and https URLs are allowed")
)

// validationError is a user-safe attribute-rule failure with its
// transport-neutral intention attached. The text is fixed at review:
// the offending raw input NEVER reaches it — it travels only in the
// wrapped chain (below), for the logs of any transport that keeps it.
type validationError string

func (e validationError) Error() string         { return string(e) }
func (e validationError) ErrorKind() kinds.Kind { return kinds.Validation }

// LongURL is the validated URL value the system redirects to: absolute,
// http/https, with a host and no userinfo (rule details in NewLongURL).
// Sealed: the only way to build one is NewLongURL.
type LongURL struct {
	value string
}

// NewLongURL applies the v1 URL rules and returns the value object.
//
// Rules, minimal and documented:
//
//   - non-empty after trimming surrounding whitespace (users paste URLs
//     with stray spaces; trimming here is input hygiene, not business
//     mutation — the stored target keeps its trimmed form);
//   - must parse as an absolute URL (net/url.Parse);
//   - scheme must be http or https — anything else (ftp, javascript,
//     data, ...) is rejected outright: v1 codes are meant to be visited
//     in browsers, and javascript:/data: URLs are the classic phishing
//     vector for a redirector;
//   - host must be non-empty ("http://" is not a usable target);
//   - userinfo (http://user:pass@host) is rejected: it exists to confuse
//     viewers about the real destination (evil@example.com tricks) and
//     has no legitimate v1 use. This is the one deliberate extra rule.
//
// Fragments and query strings are preserved as-is.
//
// Raw offending input appears ONLY inside wrapped chain errors for the
// logs: the returned error wraps the matched sentinel (matching with
// errors.Is through the chain), so presentations that classify by Kind
// find the fixed user-safe text, and the full detail (with the quoted
// input) reaches logs only. The zero value is never valid; on error the
// caller receives it.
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

// NewLongURLStored builds the value object from a value already stored in
// the system (read-side trusted rehydration): no rule re-run — the value
// passed the rules when it was written; revalidating here would only add
// a failure mode for data that already succeeded them.
func NewLongURLStored(storedValue string) LongURL { return LongURL{value: storedValue} }
