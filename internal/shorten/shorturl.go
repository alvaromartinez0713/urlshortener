package shorten

import (
	"context"
	"errors"

	kinds "urlshortener/internal/errors"
	"urlshortener/internal/shorten/valueobjects"
)

// ShortURL is the mapping between a short code and the long URL it resolves to.
type ShortURL struct {
	target valueobjects.LongURL
	code   valueobjects.Code
}

// NewShortURL validates the long URL and builds a ShortURL with the code drawn from gen (random base62, S4).
func NewShortURL(ctx context.Context, rawLongURL string, gen CodeGenerator) (ShortURL, error) {
	target, err := valueobjects.NewLongURL(rawLongURL)
	if err != nil {
		return ShortURL{}, err
	}

	code, err := gen.NextCode(ctx)
	if err != nil {
		return ShortURL{}, errors.Join(
			kinds.Declare(kinds.Internal, "code generation failed"), err)
	}

	encoded := valueobjects.NewCodeFromSequenceOutput(code)
	return ShortURL{
		target: target,
		code:   encoded,
	}, nil
}

// NewShortURLFromRepository rehydrates a ShortURL from a stored row, refusing an empty code or target.
func NewShortURLFromRepository(code, target string) (ShortURL, error) {
	if code == "" || target == "" {
		return ShortURL{}, kinds.Declare(kinds.Internal, "stored short url is missing its code or target")
	}
	return ShortURL{
		target: valueobjects.NewLongURLStored(target),
		code:   valueobjects.NewCodeStored(code),
	}, nil
}

// Code returns the short code for this URL.
func (s ShortURL) Code() string { return s.code.String() }

// Target returns the validated long URL this code redirects to.
func (s ShortURL) Target() string { return s.target.String() }
