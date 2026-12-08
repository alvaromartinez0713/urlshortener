// Package codegen provides the production short-code generator: uniformly
// random base62 codes drawn from crypto/rand (S4). Codes are unpredictable
// and uncorrelated with each other, so writes no longer serialize behind a
// database sequence.
package codegen

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
)

const (
	minLength = 1
	maxLength = 10
)

// alphabet is the shared base62 alphabet, kept in lockstep with the value
// objects by the crosscheck test.
const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// RandomGenerator draws codes of a fixed base62 alphabet and length.
type RandomGenerator struct {
	length int
}

// NewRandomCodeGenerator builds the generator, rejecting a length outside 1..10
// (a length below 1 cannot build codes; above 10 exceeds useful URL brevity
// and the 62^10 storage space of any realistic key).
func NewRandomCodeGenerator(length int) (*RandomGenerator, error) {
	if length < minLength || length > maxLength {
		return nil, fmt.Errorf("%w (got %d)", errLengthOutsideBounds, length)
	}
	return &RandomGenerator{length: length}, nil
}

// NextCode draws one uniformly random base62 code of the fixed length.
func (g *RandomGenerator) NextCode(_ context.Context) (string, error) {
	code := make([]byte, g.length)
	for i := range g.length {
		// Rejection sampling keeps the distribution uniform over the alphabet.
		n, err := rand.Int(rand.Reader, big.NewInt(62))
		if err != nil {
			return "", fmt.Errorf("codegen: next code: %w", err)
		}
		code[i] = alphabet[n.Int64()]
	}
	return string(code), nil
}

var _ shortenCodeGenerator = (*RandomGenerator)(nil)

// shortenCodeGenerator mirrors shorten.CodeGenerator without importing the
// slice (plain structural match keeps this driver dependency-free).
type shortenCodeGenerator interface {
	NextCode(ctx context.Context) (string, error)
}

var errLengthOutsideBounds = errors.New("codegen: requested length outside 1..10")
