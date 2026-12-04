package shorten

import (
	"errors"

	kinds "urlshortener/internal/errors"
	"urlshortener/internal/shorten/valueobjects"
)

// ShortURL is the slice's entity: the mapping between a short code and
// the long URL it resolves to. It composes validated value objects and
// holds no attribute rule of its own.
type ShortURL struct {
	target valueobjects.LongURL
	code   valueobjects.Code
}

// NewShortURL validates the long URL and builds a ShortURL with a code
// derived from the next sequence of gen. Validation happens before the
// sequence is consumed, so rejected input never burns a sequence value.
// It returns the matched attribute-rule error for invalid input, an
// Internal-kind error wrapping the generator's failure otherwise; on any
// error the ShortURL is the zero value.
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

// NewShortURLFromRepository rehydrates a ShortURL from a stored row —
// trusted rehydration: the row passed validation at write time. An empty
// code or target is data corruption, refused with an Internal-kind
// error, never a client input problem.
func NewShortURLFromRepository(code, target string) (ShortURL, error) {
	if code == "" || target == "" {
		return ShortURL{}, kinds.Declare(kinds.Internal, "stored short url is missing its code or target")
	}
	return ShortURL{
		target: valueobjects.NewLongURLStored(target),
		code:   valueobjects.NewCodeStored(code),
	}, nil
}

// Code returns the short code for this URL; immutable after construction.
func (s ShortURL) Code() string { return s.code.String() }

// Target returns the validated long URL this code redirects to; immutable
// after construction.
func (s ShortURL) Target() string { return s.target.String() }

// validateLongURL exists for tests that assert through the public path.
