package shorten

import (
	"errors"

	kinds "urlshortener/internal/errors"
	"urlshortener/internal/shorten/valueobjects"
)

// ShortURL is the slice's entity: the mapping between a short code and
// the long URL it resolves to (the invariant the whole system keeps).
// It COMPOSES validated value objects — it holds no attribute rule of
// its own; its constructors only enforce the composition invariant.
type ShortURL struct {
	target valueobjects.LongURL
	code   valueobjects.Code
}

// NewShortURL validates the long URL and builds a ShortURL with a code
// derived from the next sequence of gen.
//
// Ordering guarantee: the URL is fully validated BEFORE the sequence is
// consumed, so rejected input never burns a sequence value and never
// produces a ShortURL.
//
// It returns the matched attribute-rule error for invalid input, or an
// Internal-kind error wrapping the generator's own failure otherwise.
// On any error the returned ShortURL is the zero value.
func NewShortURL(rawLongURL string, gen CodeGenerator) (ShortURL, error) {
	target, err := valueobjects.NewLongURL(rawLongURL)
	if err != nil {
		return ShortURL{}, err
	}

	sequence, err := gen.NextSequence()
	if err != nil {
		return ShortURL{}, errors.Join(
			kinds.Declare(kinds.Internal, "code generation failed"), err)
	}

	return ShortURL{
		target: target,
		code:   valueobjects.NewCodeFromSequenceOutput(valueobjects.Base62Encode(sequence)),
	}, nil
}

// NewShortURLFromRepository rehydrates a ShortURL from a stored row: the
// read-side counterpart of the write path. Trusted rehydration — the row
// was validated at write time, so re-running URL validation here would be
// redundant ceremony on every redirect for data that already covered the
// rules. The one refusal: an empty code or target cannot form a
// meaningful ShortURL; a row missing either is data corruption, surfaced
// as an Internal-kind error (a data-integrity failure, never a client
// input problem).
func NewShortURLFromRepository(code, target string) (ShortURL, error) {
	if code == "" || target == "" {
		return ShortURL{}, kinds.Declare(kinds.Internal, "stored short url is missing its code or target")
	}
	return ShortURL{
		target: valueobjects.NewLongURLStored(target),
		code:   valueobjects.NewCodeStored(code),
	}, nil
}

// Code returns the short code for this URL. Immutable after construction.
func (s ShortURL) Code() string { return s.code.String() }

// Target returns the validated long URL this code redirects to.
// Immutable after construction.
func (s ShortURL) Target() string { return s.target.String() }

// validateLongURL exists for tests that assert through the public path
// (pillar-based suites exercise it via the use case); the entity keeps a
// single validate gate through the VO constructor.
