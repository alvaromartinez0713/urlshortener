// Package codegen is the driver that produces short codes: uniformly random
// base62 strings drawn from crypto/rand (S4). Codes are unpredictable and
// uncorrelated, so writes no longer serialize behind a database sequence.
//
// It lives in drivers, not in the core, because producing a code is a
// mechanism. The core owns the rule — codes must not collide, and the use case
// retries a bounded number of times — and only asks for a code through its
// shorten.CodeGenerator port.
package codegen

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"

	"urlshortener/internal/shorten"
	"urlshortener/internal/shorten/valueobjects"
)

const (
	minLength = 1
	maxLength = 10
)

// RandomGenerator implements shorten.CodeGenerator by drawing uniformly random
// base62 codes of a fixed length. The alphabet comes from the slice's value
// objects, so encoding and generation share one source of truth.
type RandomGenerator struct {
	length   int
	alphabet string
}

// NewRandomCodeGenerator builds the generator, rejecting a length outside 1..10
// (a length below 1 cannot build codes; above 10 exceeds useful URL brevity and
// the 62^10 space of any realistic key).
func NewRandomCodeGenerator(length int) (*RandomGenerator, error) {
	if length < minLength || length > maxLength {
		return nil, fmt.Errorf("%w (got %d)", errLengthOutsideBounds, length)
	}
	return &RandomGenerator{length: length, alphabet: valueobjects.Base62Alphabet()}, nil
}

// NextCode draws one uniformly random base62 code of the fixed length.
func (g *RandomGenerator) NextCode(_ context.Context) (string, error) {
	radix := big.NewInt(int64(len(g.alphabet)))
	code := make([]byte, g.length)
	for i := range g.length {
		// Rejection sampling keeps the distribution uniform over the alphabet.
		n, err := rand.Int(rand.Reader, radix)
		if err != nil {
			return "", fmt.Errorf("codegen: next code: %w", err)
		}
		code[i] = g.alphabet[n.Int64()]
	}
	return string(code), nil
}

var _ shorten.CodeGenerator = (*RandomGenerator)(nil)

var errLengthOutsideBounds = errors.New("codegen: requested length outside 1..10")
