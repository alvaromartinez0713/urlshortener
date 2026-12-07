// Package acceptance is the acceptance pillar of the suite: endpoint behavior through the public HTTP interface over hand-written fakes.
package acceptance_test

import (
	"strings"
	"testing"

	redirectvo "urlshortener/internal/redirect/valueobjects"
	shortenvo "urlshortener/internal/shorten/valueobjects"
)

// deriveAlphabet black-boxes a shape predicate over every single-byte string,
// returning the exact set of bytes it accepts. A byte c is probed as a
// one-byte code, so the result is the predicate's real alphabet.
func deriveAlphabet(isPossible func(string) bool) string {
	var accepted strings.Builder
	for c := 0; c < 256; c++ {
		if isPossible(string([]byte{byte(c)})) {
			accepted.WriteByte(byte(c))
		}
	}
	return accepted.String()
}

// TestSharedAlphabetCrosscheck pins the cross-slice alphabet contract
// (ADR-004): the shorten slice's encoder alphabet and the redirect slice's
// shape predicate must accept exactly the same text, without the slices
// sharing any source. Derived from both slices' public API only; if either
// alphabet drifts from the other, redirect would 404 codes shorten produced.
func TestSharedAlphabetCrosscheck(t *testing.T) {
	shortenAlphabet := deriveAlphabet(shortenvo.IsPossibleCode)
	redirectAlphabet := deriveAlphabet(redirectvo.IsPossible)

	if shortenAlphabet != redirectAlphabet {
		t.Fatalf("alphabets diverge:\nshorten : %q\nredirect: %q", shortenAlphabet, redirectAlphabet)
	}

	// Every code the shorten encoder can emit must pass both predicates:
	// values 0..61 emit each alphabet rune once as a one-character code, so
	// this also self-checks the derivation against the real encoder.
	for v := uint64(0); v < 100_000; v++ {
		code := shortenvo.Base62Encode(v)
		if !shortenvo.IsPossibleCode(code) {
			t.Fatalf("shorten encoder emitted a code its own predicate rejects: %q (v=%d)", code, v)
		}
		if !redirectvo.IsPossible(code) {
			t.Fatalf("redirect rejects a code shorten produced: %q (v=%d)", code, v)
		}
	}
}
